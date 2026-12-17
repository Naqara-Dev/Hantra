//go:build darwin

package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReplaceMacApp builds a real disk image and swaps the app from it.
func TestReplaceMacApp(t *testing.T) {
	src := t.TempDir()
	app := filepath.Join(src, "Hantra.app", "Contents", "MacOS")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "Hantra"), []byte("new"), 0o755)
	dmg := filepath.Join(t.TempDir(), "Hantra.dmg")
	if out, err := exec.Command("hdiutil", "create", "-quiet", "-fs", "HFS+", "-srcfolder", src, "-volname", "Hantra", dmg).CombinedOutput(); err != nil {
		t.Skipf("hdiutil: %v %s", err, out)
	}

	apps := t.TempDir()
	bundle := filepath.Join(apps, "Hantra.app")
	os.MkdirAll(filepath.Join(bundle, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(bundle, "Contents", "MacOS", "Hantra"), []byte("old"), 0o755)
	os.WriteFile(filepath.Join(bundle, "Contents", "stale"), []byte("x"), 0o644)

	if err := replaceMacApp(context.Background(), dmg, bundle); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(bundle, "Contents", "MacOS", "Hantra")); string(b) != "new" {
		t.Fatalf("app binary: %q", b)
	}
	if _, err := os.Stat(filepath.Join(bundle, "Contents", "stale")); err == nil {
		t.Fatal("old files kept inside the new app")
	}
	entries, _ := os.ReadDir(apps)
	if len(entries) != 1 {
		t.Fatalf("left next to the app: %v", entries)
	}
	if out, _ := exec.Command("hdiutil", "info").Output(); strings.Contains(string(out), dmg) {
		t.Fatal("disk image still attached")
	}
}
