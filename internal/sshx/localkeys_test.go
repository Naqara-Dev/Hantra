package sshx

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestLocalKeys(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ed, err := GenerateKey("me@laptop")
	if err != nil {
		t.Fatal(err)
	}
	write("id_ed25519", ed.PrivatePEM)
	write("id_ed25519.pub", ed.AuthorizedKey)

	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	block, _ := ssh.MarshalPrivateKeyWithPassphrase(rk, "", []byte("pw"))
	write("work", string(pem.EncodeToMemory(block)))

	write("config", "Host *\n")
	write("known_hosts", "example.com ssh-ed25519 AAAA\n")
	write("notes.txt", "hello")
	write("broken", "-----BEGIN OPENSSH PRIVATE KEY-----\nnope\n-----END OPENSSH PRIVATE KEY-----\n")
	write(".hidden", ed.PrivatePEM)
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := LocalKeys(dir)
	if len(got) != 2 {
		t.Fatalf("want 2 keys, got %+v", got)
	}
	if got[0].Name != "id_ed25519" || got[0].Type != "ED25519" || got[0].Encrypted {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].Name != "work" || got[1].Type != "RSA 2048" || !got[1].Encrypted {
		t.Errorf("second: %+v", got[1])
	}
	for _, k := range got {
		if strings.Contains(k.Path, "PRIVATE") {
			t.Errorf("key data leaked: %+v", k)
		}
	}

	if n := len(LocalKeys(filepath.Join(dir, "missing"))); n != 0 {
		t.Errorf("missing dir gave %d keys", n)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if got := ExpandHome(" ~/.ssh/id_rsa "); got != filepath.Join(home, ".ssh", "id_rsa") {
		t.Errorf("got %q", got)
	}
	if got := ExpandHome("~other/x"); got != "~other/x" {
		t.Errorf("got %q", got)
	}
	abs := filepath.Join(home, "k")
	if got := ExpandHome(abs); got != abs {
		t.Errorf("got %q", got)
	}
}
