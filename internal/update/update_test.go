package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{
		{"0.1.0", "0.1.1", true},
		{"0.1.0", "v0.2.0", true},
		{"0.9.9", "0.10.0", true},
		{"1.0.0", "0.9.0", false},
		{"0.1.0", "0.1.0", false},
		{"0.1.0-dev", "0.1.0", true},
		{"0.1.0", "0.1.0-rc.1", false},
		{"0.1.0-rc.1", "0.1.0-rc.2", true},
		{"0.1.0-rc.2", "0.1.0-rc.10", true},
		{"0.1.0-rc.1", "0.1.0", true},
		{"garbage", "0.2.0", false},
		{"0.1.0", "latest", false},
		{"0.1.0", "0.2.0; rm -rf /", false},
	} {
		if got := Newer(c.cur, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.cur, c.latest, got)
		}
	}
}

func TestPlan(t *testing.T) {
	for _, c := range []struct {
		goos, arch string
		headless   bool
		exe, img   string
		want       Plan
	}{
		{"darwin", "arm64", false, "/Applications/Hantra.app/Contents/MacOS/Hantra", "", Plan{MacApp, "Hantra-macos-universal.dmg", "/Applications/Hantra.app"}},
		{"darwin", "arm64", false, "/Users/x/go/bin/hantra", "", Plan{}},
		{"windows", "amd64", false, `C:\Users\x\AppData\Local\Programs\Hantra\Hantra.exe`, "", Plan{Installer, "Hantra-windows-amd64-setup.exe", `C:\Users\x\AppData\Local\Programs\Hantra\Hantra.exe`}},
		{"linux", "amd64", false, "/usr/bin/hantra", "", Plan{}},
		{"linux", "arm64", false, "/tmp/.mount_x/usr/bin/hantra", "/home/x/Hantra.AppImage", Plan{AppImage, "Hantra-linux-arm64.AppImage", "/home/x/Hantra.AppImage"}},
		{"linux", "amd64", false, "/tmp/.mount_x/usr/bin/hantra", "relative.AppImage", Plan{}},
		{"linux", "amd64", true, "/usr/local/bin/hantra", "", Plan{Binary, "hantra-server-linux-amd64.tar.gz", "/usr/local/bin/hantra"}},
		{"windows", "amd64", true, `C:\bin\hantra.exe`, "", Plan{Binary, "hantra-server-windows-amd64.zip", `C:\bin\hantra.exe`}},
	} {
		if got := plan(c.goos, c.arch, c.headless, c.exe, c.img); got != c.want {
			t.Errorf("%s %s headless=%v: %+v, want %+v", c.goos, c.exe, c.headless, got, c.want)
		}
	}
}

// fakeGitHub serves one release with the given files.
func fakeGitHub(t *testing.T, tag string, files map[string][]byte, sums string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/"+Repo+"/releases/latest":
			if tag == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/%s/releases/tag/%s","body":"Fixes.\r\nMore.","draft":false,"prerelease":false}`, tag, Repo, tag)
		case r.URL.Path == "/"+Repo+"/releases/download/"+tag+"/SHA256SUMS":
			fmt.Fprint(w, sums)
		case strings.HasPrefix(r.URL.Path, "/"+Repo+"/releases/download/"+tag+"/"):
			b, ok := files[filepath.Base(r.URL.Path)]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	oldAPI, oldDL := apiBase, downloadBase
	apiBase, downloadBase = srv.URL, srv.URL
	t.Cleanup(func() { apiBase, downloadBase = oldAPI, oldDL })
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func tarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestLatestAndFetch(t *testing.T) {
	ctx := context.Background()
	asset := "hantra-server-linux-amd64.tar.gz"
	good := tarGz(t, "hantra", []byte("#!/bin/sh\necho new\n"))
	fakeGitHub(t, "v0.2.0", map[string][]byte{asset: good, "bad.tar.gz": []byte("tampered")},
		sum(good)+"  "+asset+"\n"+sum([]byte("original"))+"  bad.tar.gz\n")

	rel, err := Latest(ctx, "Hantra/test")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "0.2.0" || rel.Notes != "Fixes.\nMore." || !strings.HasPrefix(rel.URL, "https://github.com/") {
		t.Fatalf("release: %+v", rel)
	}
	dir := t.TempDir()
	file, err := Fetch(ctx, rel, asset, dir, "Hantra/test", nil)
	if err != nil {
		t.Fatal(err)
	}

	// The archive replaces the binary in place.
	target := filepath.Join(t.TempDir(), "hantra")
	os.WriteFile(target, []byte("old"), 0o755)
	if err := replaceBinary(file, target); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "#!/bin/sh\necho new\n" {
		t.Fatalf("binary: %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".hantra-update-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}

	// A file that doesn't match its checksum is refused and removed.
	if _, err := Fetch(ctx, rel, "bad.tar.gz", dir, "Hantra/test", nil); !errors.Is(err, ErrChecksum) {
		t.Fatalf("tampered file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.tar.gz")); err == nil {
		t.Fatal("tampered file kept")
	}
	// Not listed, missing, or a path in the name.
	for _, a := range []string{"missing.tar.gz", "../x", ""} {
		if _, err := Fetch(ctx, rel, a, dir, "Hantra/test", nil); err == nil {
			t.Fatalf("%q accepted", a)
		}
	}
	// An archive without the binary changes nothing.
	os.WriteFile(target, []byte("old"), 0o755)
	other := filepath.Join(dir, "other.tar.gz")
	os.WriteFile(other, tarGz(t, "README", []byte("x")), 0o600)
	if err := replaceBinary(other, target); err == nil {
		t.Fatal("archive without hantra accepted")
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Fatal("binary changed by a bad archive")
	}
}

func TestNoRelease(t *testing.T) {
	fakeGitHub(t, "", nil, "")
	if _, err := Latest(context.Background(), "Hantra/test"); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("got %v", err)
	}
}

func TestBadTagIsNoRelease(t *testing.T) {
	fakeGitHub(t, "nightly", nil, "")
	if _, err := Latest(context.Background(), "Hantra/test"); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("got %v", err)
	}
}

func TestReadOnlyFolder(t *testing.T) {
	if os.Getuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("root can write anywhere; Windows ignores the mode")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "hantra")
	os.WriteFile(target, []byte("old"), 0o755)
	src := filepath.Join(t.TempDir(), "new")
	os.WriteFile(src, []byte("new"), 0o600)
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if err := replaceFile(src, target); !errors.Is(err, ErrPermission) {
		t.Fatalf("got %v", err)
	}
}

func TestTrimNotes(t *testing.T) {
	body := "## What's new\r\n\r\n### Adding a project\r\n- Type a path.\r\n\r\n### Install\r\n\r\n```sh\r\ncurl … | sh\r\n```\r\n\r\n**Full Changelog**: https://x"
	if got := trimNotes(body); got != "### Adding a project\n- Type a path." {
		t.Errorf("got %q", got)
	}
	// Notes made before CHANGELOG.md: only install steps, so nothing to show.
	if got := trimNotes("### Install\n\ncurl\n\n**Full Changelog**: https://x"); got != "" {
		t.Errorf("got %q", got)
	}
}
