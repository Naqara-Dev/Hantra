// Package sshx handles server access keys, host verification and the
// read only server checks.
package sshx

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
)

type KeyPair struct {
	PrivatePEM    string // OpenSSH format, unencrypted
	AuthorizedKey string // "ssh-ed25519 AAAA... comment"
	Fingerprint   string // SHA256:...
}

// GenerateKey creates a new Ed25519 key pair.
func GenerateKey(comment string) (*KeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return pairFrom(priv, pub, comment)
}

func pairFrom(priv any, pub any, comment string) (*KeyPair, error) {
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return nil, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	if comment != "" {
		line += " " + comment
	}
	return &KeyPair{
		PrivatePEM:    string(pem.EncodeToMemory(block)),
		AuthorizedKey: line,
		Fingerprint:   ssh.FingerprintSHA256(sshPub),
	}, nil
}

// ImportKey reads an existing private key (optionally passphrase
// protected) and returns it unencrypted, so it can live in the vault and
// be handed to Kamal, which cannot prompt for a passphrase.
func ImportKey(data []byte, passphrase, comment string) (*KeyPair, error) {
	var raw any
	var err error
	if passphrase == "" {
		raw, err = ssh.ParseRawPrivateKey(data)
	} else {
		raw, err = ssh.ParseRawPrivateKeyWithPassphrase(data, []byte(passphrase))
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		return nil, apperr.New(apperr.KeyPassphraseNeeded)
	}
	if err != nil {
		if passphrase != "" && strings.Contains(err.Error(), "decryption") {
			return nil, apperr.New(apperr.VaultBadPassphrase)
		}
		return nil, apperr.Wrap(apperr.KeyInvalid, err)
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return nil, apperr.Wrap(apperr.KeyInvalid, err)
	}
	cpub, ok := signer.PublicKey().(ssh.CryptoPublicKey)
	if !ok {
		return nil, apperr.New(apperr.KeyInvalid)
	}
	// ed25519 private keys come back as a pointer from ParseRawPrivateKey.
	if p, ok := raw.(*ed25519.PrivateKey); ok {
		raw = *p
	}
	return pairFrom(raw, cpub.CryptoPublicKey(), comment)
}

// Signer parses a stored private key.
func Signer(privatePEM string) (ssh.Signer, error) {
	s, err := ssh.ParsePrivateKey([]byte(privatePEM))
	if err != nil {
		return nil, apperr.Wrap(apperr.KeyInvalid, err)
	}
	return s, nil
}

// InstallCommand is the one line users can paste into their VPS
// provider's web console when they do not want to type a password here.
func InstallCommand(authorizedKey string) string {
	// Pasted into an interactive console, so no "exit" anywhere: it would
	// close the user's session. A missing final newline is added first so
	// the key never joins the last existing line.
	return `mkdir -p ~/.ssh && chmod 700 ~/.ssh && f=~/.ssh/authorized_keys && touch "$f" && chmod 600 "$f" && ` +
		`{ [ -z "$(tail -c 1 "$f")" ] || echo >> "$f"; } && ` +
		`{ grep -qxF '` + authorizedKey + `' "$f" || echo '` + authorizedKey + `' >> "$f"; }`
}
