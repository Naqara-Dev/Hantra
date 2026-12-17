// Package sysx holds small OS helpers: data folder, PATH repair, ids.
package sysx

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DataDir returns the per-user Hantra folder and makes sure it exists.
func DataDir() (string, error) {
	if d := os.Getenv("HANTRA_DATA_DIR"); d != "" {
		return d, os.MkdirAll(d, 0o700)
	}
	var base string
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support", "Hantra")
	case "windows":
		base = filepath.Join(os.Getenv("APPDATA"), "Hantra")
	default:
		cfg := os.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			cfg = filepath.Join(home, ".config")
		}
		base = filepath.Join(cfg, "hantra")
	}
	for _, sub := range []string{"", "workspaces", "logs"} {
		if err := os.MkdirAll(filepath.Join(base, sub), 0o700); err != nil {
			return "", err
		}
	}
	return base, nil
}

// FixPath adds the usual install folders for docker and git to PATH.
// Apps opened from Finder or a desktop launcher get a minimal PATH, so
// `docker` and its credential helpers would otherwise not be found.
func FixPath() {
	sep := string(os.PathListSeparator)
	current := strings.Split(os.Getenv("PATH"), sep)
	seen := map[string]bool{}
	for _, p := range current {
		seen[p] = true
	}
	home, _ := os.UserHomeDir()
	var extra []string
	switch runtime.GOOS {
	case "darwin":
		extra = []string{
			"/usr/local/bin", "/opt/homebrew/bin", "/opt/local/bin",
			filepath.Join(home, ".orbstack", "bin"),
			filepath.Join(home, ".docker", "bin"),
			filepath.Join(home, ".rd", "bin"),
			"/Applications/Docker.app/Contents/Resources/bin",
			"/Applications/OrbStack.app/Contents/MacOS/xbin",
		}
	case "windows":
		pf := os.Getenv("ProgramFiles")
		extra = []string{
			filepath.Join(pf, "Docker", "Docker", "resources", "bin"),
			filepath.Join(pf, "Git", "cmd"),
		}
	default:
		extra = []string{"/usr/local/bin", "/usr/bin", "/snap/bin", filepath.Join(home, ".local", "bin")}
	}
	for _, p := range extra {
		if p == "" || seen[p] {
			continue
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			current = append(current, p)
			seen[p] = true
		}
	}
	_ = os.Setenv("PATH", strings.Join(current, sep))
}

// NewID returns a random 16 character hex id.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func NowMs() int64 { return time.Now().UnixMilli() }

// Hostname returns a short, safe computer name for key comments.
func Hostname() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "computer"
	}
	h = strings.TrimSuffix(h, ".local")
	var b strings.Builder
	for _, r := range h {
		if r == '-' || r == '.' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "computer"
	}
	return b.String()
}
