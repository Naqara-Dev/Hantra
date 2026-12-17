//go:build windows

package sysx

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// LockDataDir makes sure only one Hantra, window or `hantra serve`, uses
// the data folder at a time. The lock ends with the process.
func LockDataDir(dir string) (bool, error) {
	f, err := os.OpenFile(filepath.Join(dir, "hantra.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, err
	}
	ol := new(windows.Overlapped)
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, ol)
	if err != nil {
		f.Close()
		if err == windows.ERROR_LOCK_VIOLATION {
			return false, nil
		}
		return false, err
	}
	held = f
	return true, nil
}

var held *os.File
