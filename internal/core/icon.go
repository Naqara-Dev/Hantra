package core

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
)

// Places frameworks keep the site icon, best first (vector and large
// bitmaps before .ico).
var iconCandidates = []string{
	"app/icon.svg", "src/app/icon.svg", "app/icon.png", "src/app/icon.png",
	"public/favicon.svg", "public/icon.svg", "static/favicon.svg", "favicon.svg", "src/favicon.svg",
	"public/apple-touch-icon.png", "static/apple-touch-icon.png", "public/favicon.png", "public/favicon-32x32.png",
	"static/favicon.png", "favicon.png", "src/assets/favicon.png",
	"app/favicon.ico", "src/app/favicon.ico", "public/favicon.ico", "static/favicon.ico", "favicon.ico", "src/favicon.ico",
}

const maxIconBytes = 256 << 10

// ProjectIcon returns the project's favicon as a data: URL, or "" when
// there is none. Only regular files inside the project folder are read;
// symlinks are ignored so a link cannot pull in a file from elsewhere.
func (c *Core) ProjectIcon(projectID string) (string, error) {
	p, err := c.DB.Project(projectID)
	if err != nil {
		return "", nil
	}
	return findIcon(c.projectDir(p)), nil
}

func findIcon(dir string) string {
	if dir == "" {
		return ""
	}
	for _, rel := range iconCandidates {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > maxIconBytes {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if mime := iconMime(rel, b); mime != "" {
			return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	return ""
}

// iconMime trusts the content, not the extension.
func iconMime(name string, b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0, 0, 1, 0}):
		return "image/x-icon"
	case strings.HasSuffix(name, ".svg"):
		head := bytes.ToLower(b[:min(len(b), 1024)])
		if bytes.Contains(head, []byte("<svg")) {
			return "image/svg+xml"
		}
	}
	return ""
}
