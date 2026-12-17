// Package vault stores every secret Hantra handles: server access keys,
// git tokens, deploy keys and per project secrets.
//
// Each value is encrypted with AES-256-GCM under a random 256-bit vault
// key. The vault key itself is never written to disk in the clear:
//
//   - keychain mode: the vault key lives in the OS keychain (macOS
//     Keychain, Windows Credential Manager, Secret Service on Linux) and
//     the vault opens on its own when Hantra starts.
//   - passphrase mode: the vault key is wrapped with a key derived from
//     the user's passphrase (Argon2id). Hantra starts locked and locks
//     itself again after a period of inactivity.
//
// SQLite only ever sees ciphertext plus non secret metadata.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"hantra/internal/apperr"
	"hantra/internal/store"
	"hantra/internal/sysx"
)

const (
	keychainService = "Hantra"
	keychainAccount = "vault-key"
	checkPlaintext  = "hantra-vault-check-v1"

	ModeKeychain   = "keychain"
	ModePassphrase = "passphrase"

	KindSSHKey    = "ssh_key"
	KindGitToken  = "git_token"
	KindGitSSHKey = "git_ssh_key"
	KindEnvSecret = "env_secret"
)

// Keyring is the subset of an OS keychain the vault needs.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, password string) error
	Delete(service, user string) error
}

type kdfParams struct {
	Time    uint32
	Memory  uint32 // KiB
	Threads uint8
}

var defaultKDF = kdfParams{Time: 3, Memory: 64 * 1024, Threads: 4}

type Vault struct {
	mu       sync.RWMutex
	db       *store.Store
	kr       Keyring
	key      []byte
	lastUse  time.Time
	onLocked func()
	now      func() time.Time
}

type Status struct {
	Initialized     bool   `json:"initialized"`
	Mode            string `json:"mode"`
	Locked          bool   `json:"locked"`
	AutoLockMinutes int    `json:"autoLockMinutes"`
	ItemCount       int    `json:"itemCount"`
	KeychainError   bool   `json:"keychainError"`
}

type Item struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Scope      string `json:"scope"`
	Name       string `json:"name"`
	Hint       string `json:"hint"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	RevealedAt int64  `json:"revealedAt"`
}

func New(db *store.Store, kr Keyring) *Vault {
	return &Vault{db: db, kr: kr, now: time.Now}
}

// OnLocked registers a callback fired when the vault locks itself.
func (v *Vault) OnLocked(fn func()) { v.onLocked = fn }

func (v *Vault) mode() string {
	m, _ := v.db.Setting("vault.mode")
	return m
}

// Open tries to unlock without user input (keychain mode).
func (v *Vault) Open() error {
	if v.mode() != ModeKeychain {
		return nil
	}
	enc, err := v.kr.Get(keychainService, keychainAccount)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, err)
	}
	key, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(key) != 32 {
		return apperr.New(apperr.KeychainUnavailable)
	}
	if err := v.verifyKey(key); err != nil {
		return err
	}
	v.setKey(key)
	return nil
}

func (v *Vault) Status() Status {
	v.mu.RLock()
	locked := v.key == nil
	v.mu.RUnlock()
	mode := v.mode()
	st := Status{Initialized: mode != "", Mode: mode, Locked: locked, AutoLockMinutes: v.autoLockMinutes()}
	if rows, err := v.db.VaultRows(""); err == nil {
		st.ItemCount = len(rows)
	}
	return st
}

func (v *Vault) autoLockMinutes() int {
	s, _ := v.db.Setting("vault.autolock_minutes")
	if s == "" {
		return 15
	}
	n, _ := strconv.Atoi(s)
	return n
}

func (v *Vault) SetAutoLockMinutes(n int) error {
	if n < 0 || n > 24*60 {
		return apperr.New(apperr.Invalid, "field", "autoLock")
	}
	return v.db.SetSetting("vault.autolock_minutes", strconv.Itoa(n))
}

// Init creates the vault. passphrase is required in passphrase mode.
func (v *Vault) Init(mode, passphrase string) error {
	if v.mode() != "" {
		return apperr.New(apperr.Invalid, "field", "vault")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := v.storeKey(mode, key, passphrase); err != nil {
		return err
	}
	check, err := seal(key, []byte(checkPlaintext), []byte("check"))
	if err != nil {
		return err
	}
	if err := v.db.SetSetting("vault.check", check); err != nil {
		return err
	}
	if err := v.db.SetSetting("vault.mode", mode); err != nil {
		return err
	}
	v.setKey(key)
	return nil
}

func (v *Vault) storeKey(mode string, key []byte, passphrase string) error {
	switch mode {
	case ModeKeychain:
		if err := v.kr.Set(keychainService, keychainAccount, base64.StdEncoding.EncodeToString(key)); err != nil {
			return apperr.Wrap(apperr.KeychainUnavailable, err)
		}
		_ = v.db.DeleteSetting("vault.wrapped")
		_ = v.db.DeleteSetting("vault.salt")
		_ = v.db.DeleteSetting("vault.kdf")
	case ModePassphrase:
		if len([]rune(passphrase)) < 8 {
			return apperr.New(apperr.Invalid, "field", "passphrase", "min", "8")
		}
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return err
		}
		kek := derive(passphrase, salt, defaultKDF)
		wrapped, err := seal(kek, key, []byte("vault-key"))
		if err != nil {
			return err
		}
		p := defaultKDF
		_ = v.db.SetSetting("vault.kdf", fmt.Sprintf("argon2id:%d:%d:%d", p.Time, p.Memory, p.Threads))
		_ = v.db.SetSetting("vault.salt", base64.StdEncoding.EncodeToString(salt))
		if err := v.db.SetSetting("vault.wrapped", wrapped); err != nil {
			return err
		}
	default:
		return apperr.New(apperr.Invalid, "field", "mode")
	}
	return nil
}

func derive(pass string, salt []byte, p kdfParams) []byte {
	return argon2.IDKey([]byte(pass), salt, p.Time, p.Memory, p.Threads, 32)
}

func (v *Vault) unwrap(passphrase string) ([]byte, error) {
	wrapped, _ := v.db.Setting("vault.wrapped")
	saltB64, _ := v.db.Setting("vault.salt")
	kdf, _ := v.db.Setting("vault.kdf")
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil || wrapped == "" {
		return nil, apperr.New(apperr.VaultNotInitialized)
	}
	p := defaultKDF
	if parts := strings.Split(kdf, ":"); len(parts) == 4 && parts[0] == "argon2id" {
		t, _ := strconv.Atoi(parts[1])
		m, _ := strconv.Atoi(parts[2])
		th, _ := strconv.Atoi(parts[3])
		if t > 0 && m > 0 && th > 0 {
			p = kdfParams{uint32(t), uint32(m), uint8(th)}
		}
	}
	key, err := open(derive(passphrase, salt, p), wrapped, []byte("vault-key"))
	if err != nil {
		return nil, apperr.New(apperr.VaultBadPassphrase)
	}
	return key, nil
}

func (v *Vault) verifyKey(key []byte) error {
	check, _ := v.db.Setting("vault.check")
	pt, err := open(key, check, []byte("check"))
	if err != nil || subtle.ConstantTimeCompare(pt, []byte(checkPlaintext)) != 1 {
		return apperr.New(apperr.VaultBadPassphrase)
	}
	return nil
}

func (v *Vault) Unlock(passphrase string) error {
	switch v.mode() {
	case "":
		return apperr.New(apperr.VaultNotInitialized)
	case ModeKeychain:
		return v.Open()
	}
	key, err := v.unwrap(passphrase)
	if err != nil {
		return err
	}
	if err := v.verifyKey(key); err != nil {
		return err
	}
	v.setKey(key)
	return nil
}

// Lock forgets the vault key. Only meaningful in passphrase mode, but
// allowed in keychain mode too (Unlock reopens from the keychain).
func (v *Vault) Lock() {
	v.mu.Lock()
	wipe(v.key)
	v.key = nil
	v.mu.Unlock()
	if v.onLocked != nil {
		v.onLocked()
	}
}

// SetPassphrase switches to passphrase mode, or changes the passphrase.
func (v *Vault) SetPassphrase(current, next string) error {
	key, err := v.currentKey()
	if err != nil {
		return err
	}
	if v.mode() == ModePassphrase {
		if _, err := v.unwrap(current); err != nil {
			return err
		}
	}
	if err := v.storeKey(ModePassphrase, key, next); err != nil {
		return err
	}
	_ = v.kr.Delete(keychainService, keychainAccount)
	return v.db.SetSetting("vault.mode", ModePassphrase)
}

// UseKeychain switches back to keychain mode.
func (v *Vault) UseKeychain(current string) error {
	key, err := v.currentKey()
	if err != nil {
		return err
	}
	if v.mode() == ModePassphrase {
		if _, err := v.unwrap(current); err != nil {
			return err
		}
	}
	if err := v.storeKey(ModeKeychain, key, ""); err != nil {
		return err
	}
	return v.db.SetSetting("vault.mode", ModeKeychain)
}

func (v *Vault) setKey(key []byte) {
	v.mu.Lock()
	v.key = key
	v.lastUse = v.now()
	v.mu.Unlock()
}

func (v *Vault) currentKey() ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return nil, apperr.New(apperr.VaultLocked)
	}
	v.lastUse = v.now()
	return v.key, nil
}

// Touch keeps the vault open while a long task (a deploy) is running.
func (v *Vault) Touch() {
	v.mu.Lock()
	if v.key != nil {
		v.lastUse = v.now()
	}
	v.mu.Unlock()
}

// CheckIdle locks the vault when it has been idle too long. Call it
// periodically. Keychain mode never auto locks.
func (v *Vault) CheckIdle() {
	if v.mode() != ModePassphrase {
		return
	}
	mins := v.autoLockMinutes()
	if mins == 0 {
		return
	}
	v.mu.RLock()
	idle := v.key != nil && v.now().Sub(v.lastUse) > time.Duration(mins)*time.Minute
	v.mu.RUnlock()
	if idle {
		v.Lock()
	}
}

func (v *Vault) Unlocked() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.key != nil
}

// Put creates or replaces the secret identified by (scope, name).
func (v *Vault) Put(kind, scope, name, value, hint string) (*Item, error) {
	key, err := v.currentKey()
	if err != nil {
		return nil, err
	}
	now := sysx.NowMs()
	row, err := v.db.VaultRowByName(scope, name)
	if errors.Is(err, store.ErrNotFound) {
		row = &store.VaultRow{ID: sysx.NewID(), Kind: kind, Scope: scope, Name: name, CreatedAt: now}
	} else if err != nil {
		return nil, err
	}
	row.Kind = kind
	row.Hint = hint
	row.UpdatedAt = now
	nonce, ct, err := sealRaw(key, []byte(value), aad(row))
	if err != nil {
		return nil, err
	}
	row.Nonce, row.Ciphertext = nonce, ct
	if err := v.db.SaveVaultRow(row); err != nil {
		return nil, err
	}
	return toItem(row), nil
}

func (v *Vault) Get(id string) (string, error) {
	key, err := v.currentKey()
	if err != nil {
		return "", err
	}
	row, err := v.db.VaultRow(id)
	if err != nil {
		return "", apperr.Wrap(apperr.NotFound, err, "what", "secret")
	}
	return decryptRow(key, row)
}

func (v *Vault) GetByName(scope, name string) (string, error) {
	key, err := v.currentKey()
	if err != nil {
		return "", err
	}
	row, err := v.db.VaultRowByName(scope, name)
	if err != nil {
		return "", apperr.Wrap(apperr.NotFound, err, "what", "secret", "name", name)
	}
	return decryptRow(key, row)
}

// Reveal returns a value for display and records when it was shown.
func (v *Vault) Reveal(id string) (string, error) {
	val, err := v.Get(id)
	if err == nil {
		_ = v.db.TouchVaultRevealed(id, sysx.NowMs())
	}
	return val, err
}

func (v *Vault) List(scopePrefix string) ([]Item, error) {
	rows, err := v.db.VaultRows(scopePrefix)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, *toItem(r))
	}
	return out, nil
}

func (v *Vault) Delete(id string) error { return v.db.DeleteVaultRow(id) }

func (v *Vault) DeleteByName(scope, name string) error {
	row, err := v.db.VaultRowByName(scope, name)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return v.db.DeleteVaultRow(row.ID)
}

func (v *Vault) DeleteScope(scope string) error { return v.db.DeleteVaultScope(scope) }

func toItem(r *store.VaultRow) *Item {
	return &Item{ID: r.ID, Kind: r.Kind, Scope: r.Scope, Name: r.Name, Hint: r.Hint, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, RevealedAt: r.RevealedAt}
}

func aad(r *store.VaultRow) []byte {
	return []byte(r.ID + "|" + r.Kind + "|" + r.Scope + "|" + r.Name)
}

func decryptRow(key []byte, r *store.VaultRow) (string, error) {
	pt, err := openRaw(key, r.Nonce, r.Ciphertext, aad(r))
	if err != nil {
		return "", apperr.Wrap(apperr.VaultBadPassphrase, errors.New("secret could not be decrypted"))
	}
	return string(pt), nil
}

// Hint helpers: safe, non secret summaries shown in the vault list. The
// last four characters are shown only for long values such as API keys,
// where they give away almost nothing; shorter ones stay fully masked.
func MaskHint(value string) string {
	r := []rune(strings.TrimSpace(value))
	if len(r) < 16 {
		return "••••"
	}
	return "••••" + string(r[len(r)-4:])
}

func sealRaw(key, plaintext, ad []byte) (nonce, ct []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, gcm.Seal(nil, nonce, plaintext, ad), nil
}

func openRaw(key, nonce, ct, ad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ct, ad)
}

func seal(key, plaintext, ad []byte) (string, error) {
	nonce, ct, err := sealRaw(key, plaintext, ad)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(append(nonce, ct...)), nil
}

func open(key []byte, encoded string, ad []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) < 12 {
		return nil, errors.New("bad ciphertext")
	}
	return openRaw(key, raw[:12], raw[12:], ad)
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
