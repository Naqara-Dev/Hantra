//go:build e2e

package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestRealRelease updates against the published release on GitHub:
// HANTRA_UPDATE_REAL=1 go test -tags e2e -run TestRealRelease ./internal/update
func TestRealRelease(t *testing.T) {
	if os.Getenv("HANTRA_UPDATE_REAL") == "" {
		t.Skip("set HANTRA_UPDATE_REAL=1 to download the real release")
	}
	ctx := context.Background()
	rel, err := Latest(ctx, "Hantra/e2e")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("latest: %s %s", rel.Tag, rel.URL)
	if !Newer("0.0.1", rel.Version) {
		t.Fatalf("0.0.1 should update to %s", rel.Version)
	}

	// The headless binary for this machine replaces a fake old one.
	asset := "hantra-server-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	dir := t.TempDir()
	file, err := Fetch(ctx, rel, asset, dir, "Hantra/e2e", nil)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "hantra")
	os.WriteFile(target, []byte("old"), 0o755)
	if err := replaceBinary(file, target); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(target, "version").Output()
	if err != nil || strings.TrimSpace(string(out)) != rel.Version {
		t.Fatalf("new binary says %q, %v", out, err)
	}

	if runtime.GOOS != "darwin" {
		return
	}
	// The app from the real disk image replaces an old bundle.
	dmg, err := Fetch(ctx, rel, "Hantra-macos-universal.dmg", dir, "Hantra/e2e", nil)
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "Hantra.app")
	os.MkdirAll(filepath.Join(bundle, "Contents", "MacOS"), 0o755)
	if err := replaceMacApp(ctx, dmg, bundle); err != nil {
		t.Fatal(err)
	}
	v, err := exec.Command("defaults", "read", filepath.Join(bundle, "Contents", "Info.plist"), "CFBundleShortVersionString").Output()
	if err != nil || strings.TrimSpace(string(v)) != strings.SplitN(rel.Version, "-", 2)[0] {
		t.Fatalf("app version %q, %v", v, err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", bundle).CombinedOutput(); err != nil {
		t.Logf("codesign (unsigned builds fail this): %s", out)
	}
}
