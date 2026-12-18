package sshx

import (
	"crypto/rsa"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// LocalKey describes a private key found on this computer. It never
// carries the key itself.
type LocalKey struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Type      string `json:"type"` // "ED25519", "RSA 4096", "ECDSA 256", or "" if unknown
	Encrypted bool   `json:"encrypted"`
}

// skipNames are files in ~/.ssh that are never private keys.
var skipNames = map[string]bool{"config": true, "known_hosts": true, "known_hosts.old": true, "authorized_keys": true, "authorized_keys2": true, "environment": true, "rc": true}

// LocalKeys lists the private keys directly inside dir (normally ~/.ssh).
// Unreadable or unrecognised files are left out.
func LocalKeys(dir string) []LocalKey {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []LocalKey{}
	}
	keys := []LocalKey{}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || skipNames[name] || strings.HasPrefix(name, ".") ||
			strings.HasSuffix(name, ".pub") || strings.HasSuffix(name, "-cert.pub") {
			continue
		}
		if info, err := e.Info(); err != nil || info.Size() == 0 || info.Size() > 64*1024 {
			continue
		}
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(data), "PRIVATE KEY-----") {
			continue
		}
		k := LocalKey{Path: p, Name: name}
		var pub ssh.PublicKey
		signer, err := ssh.ParsePrivateKey(data)
		var missing *ssh.PassphraseMissingError
		switch {
		case err == nil:
			pub = signer.PublicKey()
		case errors.As(err, &missing):
			k.Encrypted = true
			pub = missing.PublicKey
		default:
			continue
		}
		if pub == nil {
			pub = readPub(p + ".pub")
		}
		k.Type = keyType(pub)
		clear(data)
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		// The usual default names first.
		di, dj := strings.HasPrefix(keys[i].Name, "id_"), strings.HasPrefix(keys[j].Name, "id_")
		if di != dj {
			return di
		}
		return keys[i].Name < keys[j].Name
	})
	return keys
}

func readPub(p string) ssh.PublicKey {
	b, err := os.ReadFile(p)
	if err != nil || len(b) > 64*1024 {
		return nil
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(b)
	if err != nil {
		return nil
	}
	return pub
}

func keyType(pub ssh.PublicKey) string {
	if pub == nil {
		return ""
	}
	switch t := pub.Type(); {
	case t == ssh.KeyAlgoED25519:
		return "ED25519"
	case t == ssh.KeyAlgoRSA:
		if c, ok := pub.(ssh.CryptoPublicKey); ok {
			if r, ok := c.CryptoPublicKey().(*rsa.PublicKey); ok {
				return "RSA " + strconv.Itoa(r.N.BitLen())
			}
		}
		return "RSA"
	case strings.HasPrefix(t, "ecdsa-sha2-nistp"):
		return "ECDSA " + strings.TrimPrefix(t, "ecdsa-sha2-nistp")
	case strings.HasPrefix(t, "sk-"):
		return "Security key"
	default:
		return strings.ToUpper(t)
	}
}

// ExpandHome turns a leading "~" into the user's home folder, the way a
// shell would, so a typed "~/.ssh/id_rsa" works.
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, p[1:])
}
