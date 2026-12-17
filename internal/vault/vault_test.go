package vault

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/store"
)

func newVault(t *testing.T) (*Vault, *store.Store, *MemKeyring) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	kr := NewMemKeyring()
	return New(db, kr), db, kr
}

func TestKeychainModeRoundTrip(t *testing.T) {
	v, db, kr := newVault(t)
	if err := v.Init(ModeKeychain, ""); err != nil {
		t.Fatal(err)
	}
	it, err := v.Put(KindEnvSecret, "target:1", "DATABASE_URL", "postgres://u:supersecret@db/app", "")
	if err != nil {
		t.Fatal(err)
	}
	// Ciphertext in SQLite must not contain the plaintext.
	row, _ := db.VaultRow(it.ID)
	if bytes.Contains(row.Ciphertext, []byte("supersecret")) {
		t.Fatal("plaintext leaked into ciphertext")
	}
	// A fresh vault on the same db reopens from the keychain.
	v2 := New(db, kr)
	if err := v2.Open(); err != nil {
		t.Fatal(err)
	}
	got, err := v2.Get(it.ID)
	if err != nil || got != "postgres://u:supersecret@db/app" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestPassphraseMode(t *testing.T) {
	v, db, kr := newVault(t)
	if err := v.Init(ModeKeychain, ""); err != nil {
		t.Fatal(err)
	}
	it, _ := v.Put(KindGitToken, "git:a", "token", "ghp_abcdefghijkl", MaskHint("ghp_abcdefghijkl"))
	if err := v.SetPassphrase("", "short"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected invalid for short passphrase, got %v", err)
	}
	if err := v.SetPassphrase("", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if _, err := kr.Get(keychainService, keychainAccount); err == nil {
		t.Fatal("keychain entry should be removed in passphrase mode")
	}
	v.Lock()
	if _, err := v.Get(it.ID); !apperr.Is(err, apperr.VaultLocked) {
		t.Fatalf("expected locked, got %v", err)
	}
	v2 := New(db, kr)
	if err := v2.Unlock("wrong passphrase"); !apperr.Is(err, apperr.VaultBadPassphrase) {
		t.Fatalf("expected bad passphrase, got %v", err)
	}
	if err := v2.Unlock("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if got, _ := v2.Get(it.ID); got != "ghp_abcdefghijkl" {
		t.Fatalf("got %q", got)
	}
	if err := v2.UseKeychain("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	v3 := New(db, kr)
	if err := v3.Open(); err != nil {
		t.Fatal(err)
	}
}

func TestAutoLock(t *testing.T) {
	v, _, _ := newVault(t)
	if err := v.Init(ModePassphrase, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	_ = v.SetAutoLockMinutes(1)
	base := time.Now()
	v.now = func() time.Time { return base }
	v.Touch()
	v.now = func() time.Time { return base.Add(2 * time.Minute) }
	locked := false
	v.OnLocked(func() { locked = true })
	v.CheckIdle()
	if v.Unlocked() || !locked {
		t.Fatal("vault should auto lock")
	}
}

func TestTamperedRowFails(t *testing.T) {
	v, db, _ := newVault(t)
	_ = v.Init(ModeKeychain, "")
	it, _ := v.Put(KindEnvSecret, "target:1", "A", "value-a", "")
	row, _ := db.VaultRow(it.ID)
	row.Scope = "target:2" // move the ciphertext to another project
	_, _ = db.DB.Exec(`UPDATE vault_items SET scope = ? WHERE id = ?`, row.Scope, row.ID)
	if _, err := v.Get(it.ID); err == nil {
		t.Fatal("moved ciphertext must not decrypt")
	}
}

func TestMaskHint(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "••••",
		"short":                  "••••",
		"ui-secret-7781":         "••••", // 14 chars: too short to show any of it
		"sk_test_51Hx9Qe2f8Kp4a": "••••Kp4a",
	} {
		if got := MaskHint(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
