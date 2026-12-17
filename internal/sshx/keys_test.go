package sshx

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

var (
	keyA = "ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte("an existing key of the server owner")) + " old@laptop"
	keyH = "ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte("the key hantra installed")) + " hantra"
)

func runScript(t *testing.T, home, script string) error {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), "HOME="+home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("script output: %s", out)
	}
	return err
}

func authFile(t *testing.T, home, content string) string {
	t.Helper()
	p := filepath.Join(home, ".ssh", "authorized_keys")
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestKeyScripts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	if !validKeyLine(keyA) || !validKeyLine(keyH) {
		t.Fatal("test keys must be valid")
	}

	t.Run("install keeps a last line without newline intact", func(t *testing.T) {
		home := t.TempDir()
		p := authFile(t, home, keyA) // no trailing newline
		if err := runScript(t, home, installKeyScript(keyH)); err != nil {
			t.Fatal(err)
		}
		if err := runScript(t, home, installKeyScript(keyH)); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		if string(b) != keyA+"\n"+keyH+"\n" {
			t.Fatalf("got %q", b)
		}
	})

	t.Run("install into a missing folder", func(t *testing.T) {
		home := t.TempDir()
		if err := runScript(t, home, installKeyScript(keyH)); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(home, ".ssh", "authorized_keys")
		b, _ := os.ReadFile(p)
		fi, _ := os.Stat(p)
		if string(b) != keyH+"\n" || fi.Mode().Perm() != 0o600 {
			t.Fatalf("got %q %v", b, fi.Mode())
		}
	})

	t.Run("remove keeps other keys", func(t *testing.T) {
		home := t.TempDir()
		p := authFile(t, home, keyA+"\n"+keyH+"\n# note\n")
		if err := runScript(t, home, removeKeyScript(keyH)); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		if string(b) != keyA+"\n# note\n" {
			t.Fatalf("got %q", b)
		}
		left, _ := filepath.Glob(filepath.Join(home, ".ssh", "*.hantra.*"))
		if len(left) != 0 {
			t.Fatalf("temp files left: %v", left)
		}
	})

	t.Run("remove of an absent key changes nothing", func(t *testing.T) {
		home := t.TempDir()
		p := authFile(t, home, keyA+"\n")
		before, _ := os.Stat(p)
		if err := runScript(t, home, removeKeyScript(keyH)); err != nil {
			t.Fatal(err)
		}
		after, _ := os.Stat(p)
		if !os.SameFile(before, after) {
			t.Fatal("file was replaced")
		}
	})

	t.Run("remove leaves the file alone when it can't be read", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads everything")
		}
		home := t.TempDir()
		p := authFile(t, home, keyA+"\n"+keyH+"\n")
		os.Chmod(p, 0o000)
		defer os.Chmod(p, 0o600)
		runScript(t, home, removeKeyScript(keyH))
		os.Chmod(p, 0o600)
		b, _ := os.ReadFile(p)
		if string(b) != keyA+"\n"+keyH+"\n" {
			t.Fatalf("file changed: %q", b)
		}
	})

	t.Run("remove refuses a linked file", func(t *testing.T) {
		home := t.TempDir()
		real := filepath.Join(t.TempDir(), "keys")
		os.WriteFile(real, []byte(keyA+"\n"+keyH+"\n"), 0o600)
		os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
		os.Symlink(real, filepath.Join(home, ".ssh", "authorized_keys"))
		if err := runScript(t, home, removeKeyScript(keyH)); err == nil {
			t.Fatal("expected an error")
		}
		if fi, _ := os.Lstat(filepath.Join(home, ".ssh", "authorized_keys")); fi.Mode()&os.ModeSymlink == 0 {
			t.Fatal("link was replaced")
		}
	})
}
