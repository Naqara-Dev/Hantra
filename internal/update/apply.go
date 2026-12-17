package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrPermission means Hantra may not write where it is installed.
var ErrPermission = errors.New("no permission to replace the installed copy")

// Apply puts the downloaded file in place and returns a function that
// starts the new version once this process has exited. The caller quits
// right after calling it.
func Apply(ctx context.Context, p Plan, file string) (func() error, error) {
	switch p.Method {
	case Binary:
		return nil, replaceBinary(file, p.Target)
	case MacApp:
		if err := replaceMacApp(ctx, file, p.Target); err != nil {
			return nil, err
		}
		return func() error {
			return startAfterExit(`while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; open "$2"`, p.Target)
		}, nil
	case AppImage:
		if err := replaceFile(file, p.Target); err != nil {
			return nil, err
		}
		return func() error {
			return startAfterExit(`while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; exec "$2" >/dev/null 2>&1`, p.Target)
		}, nil
	case Installer:
		// The setup replaces the app itself, so it must run after we quit.
		return func() error { return runWindowsSetup(file, p.Target) }, nil
	}
	return nil, fmt.Errorf("this copy of Hantra updates through its package manager")
}

func startAfterExit(script, target string) error {
	cmd := exec.Command("/bin/sh", "-c", script, "sh", strconv.Itoa(os.Getpid()), target)
	detach(cmd)
	return cmd.Start()
}

func runWindowsSetup(setup, exe string) error {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	script := fmt.Sprintf("Wait-Process -Id %d -ErrorAction SilentlyContinue; "+
		"Start-Process -Wait -FilePath %s -ArgumentList '/S'; Start-Process -FilePath %s",
		os.Getpid(), q(setup), q(exe))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	detach(cmd)
	return cmd.Start()
}

// replaceMacApp copies Hantra.app out of the disk image next to the
// installed bundle, then swaps the two so a failure leaves the old app.
func replaceMacApp(ctx context.Context, dmg, bundle string) error {
	mnt, err := os.MkdirTemp(filepath.Dir(dmg), "mnt")
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mnt, dmg).CombinedOutput()
	if err != nil {
		return fmt.Errorf("open disk image: %v: %s", err, strings.TrimSpace(string(out)))
	}
	defer exec.Command("hdiutil", "detach", "-force", mnt).Run()

	apps, _ := filepath.Glob(filepath.Join(mnt, "*.app"))
	if len(apps) != 1 {
		return fmt.Errorf("disk image has %d apps", len(apps))
	}
	dir := filepath.Dir(bundle)
	staging := filepath.Join(dir, ".Hantra-update.app")
	_ = os.RemoveAll(staging)
	if out, err := exec.CommandContext(ctx, "ditto", apps[0], staging).CombinedOutput(); err != nil {
		_ = os.RemoveAll(staging)
		if isPermission(string(out)) {
			return ErrPermission
		}
		return fmt.Errorf("copy app: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if _, err := os.Stat(filepath.Join(staging, "Contents", "MacOS")); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("copied app is incomplete")
	}
	old := filepath.Join(dir, ".Hantra-old-"+strconv.FormatInt(time.Now().Unix(), 10)+".app")
	if err := os.Rename(bundle, old); err != nil {
		_ = os.RemoveAll(staging)
		return permission(err)
	}
	if err := os.Rename(staging, bundle); err != nil {
		_ = os.Rename(old, bundle)
		_ = os.RemoveAll(staging)
		return permission(err)
	}
	_ = os.RemoveAll(old)
	return nil
}

// replaceBinary takes the hantra executable out of the release archive.
func replaceBinary(archive, target string) error {
	name := "hantra"
	if strings.HasSuffix(target, ".exe") {
		name = "hantra.exe"
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".hantra-update-*")
	if err != nil {
		return permission(err)
	}
	defer os.Remove(tmp.Name())
	var found bool
	if strings.HasSuffix(archive, ".zip") {
		found, err = fromZip(archive, name, tmp)
	} else {
		found, err = fromTarGz(archive, name, tmp)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%s is not in the release archive", name)
	}
	return swap(tmp.Name(), target)
}

func fromTarGz(path, name string, w io.Writer) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == name {
			_, err = io.Copy(w, io.LimitReader(tr, 1<<30))
			return true, err
		}
	}
}

func fromZip(path, name string, w io.Writer) (bool, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return false, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().Mode().IsRegular() && filepath.Base(f.Name) == name {
			rc, err := f.Open()
			if err != nil {
				return false, err
			}
			defer rc.Close()
			_, err = io.Copy(w, io.LimitReader(rc, 1<<30))
			return true, err
		}
	}
	return false, nil
}

// replaceFile copies src next to target, then swaps it in.
func replaceFile(src, target string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), ".hantra-update-*")
	if err != nil {
		return permission(err)
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return swap(tmp.Name(), target)
}

// swap makes newFile the target. A running Windows executable can be
// renamed but not overwritten, so it moves aside first.
func swap(newFile, target string) error {
	if err := os.Chmod(newFile, 0o755); err != nil {
		return err
	}
	if filepath.Ext(target) == ".exe" {
		old := target + ".old"
		_ = os.Remove(old)
		if err := os.Rename(target, old); err != nil {
			return permission(err)
		}
		if err := os.Rename(newFile, target); err != nil {
			_ = os.Rename(old, target)
			return permission(err)
		}
		return nil
	}
	return permission(os.Rename(newFile, target))
}

func permission(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return ErrPermission
	}
	return err
}

func isPermission(out string) bool {
	return strings.Contains(out, "Permission denied") || strings.Contains(out, "Operation not permitted")
}

// CleanupOld removes what an earlier update left behind: on Windows the
// replaced executable can only be deleted once it no longer runs.
func CleanupOld() {
	exe, err := os.Executable()
	if err != nil || filepath.Ext(exe) != ".exe" {
		return
	}
	_ = os.Remove(exe + ".old")
}
