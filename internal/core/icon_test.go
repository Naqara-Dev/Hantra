package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindIcon(t *testing.T) {
	dir := t.TempDir()
	if findIcon(dir) != "" || findIcon("") != "" {
		t.Fatal("empty folder has no icon")
	}
	write := func(rel string, b []byte) {
		p := filepath.Join(dir, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Wrong content behind a right name is ignored.
	write("public/favicon.svg", []byte("not an image"))
	write("public/favicon.ico", []byte{0, 0, 1, 0, 1, 0})
	if got := findIcon(dir); !strings.HasPrefix(got, "data:image/x-icon;base64,") {
		t.Fatalf("ico: %q", got)
	}
	// A vector icon wins over the .ico.
	write("app/icon.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`))
	if got := findIcon(dir); !strings.HasPrefix(got, "data:image/svg+xml;base64,") {
		t.Fatalf("svg: %q", got[:30])
	}
	// Too large files and symlinks are skipped.
	big := t.TempDir()
	_ = os.WriteFile(filepath.Join(big, "favicon.png"), append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, maxIconBytes)...), 0o644)
	if findIcon(big) != "" {
		t.Fatal("oversized icon must be skipped")
	}
	link := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.png")
	_ = os.WriteFile(outside, []byte("\x89PNG\r\n\x1a\nxx"), 0o644)
	_ = os.Symlink(outside, filepath.Join(link, "favicon.png"))
	if findIcon(link) != "" {
		t.Fatal("symlinked icon must be skipped")
	}
}
