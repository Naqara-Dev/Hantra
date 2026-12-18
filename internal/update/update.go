// Package update finds new Hantra releases on GitHub, downloads the right
// file for this computer, checks it against the release's SHA256SUMS and
// puts it in place. Nothing is sent besides the plain HTTPS requests.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const Repo = "Naqara-Dev/Hantra"

// Overridden in tests.
var (
	apiBase      = "https://api.github.com"
	downloadBase = "https://github.com"
	client       = &http.Client{Timeout: 10 * time.Minute}
)

// InstallCommand installs or updates Hantra where the app can't replace
// itself, such as a .deb or .rpm install.
const InstallCommand = "curl -fsSL https://raw.githubusercontent.com/" + Repo + "/main/install.sh | sh"

// Release is a published, non-draft, non-prerelease version.
type Release struct {
	Version     string `json:"version"` // without the leading v
	Tag         string `json:"tag"`
	URL         string `json:"url"`
	Notes       string `json:"notes"`
	PublishedAt string `json:"publishedAt"`
}

var tagRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context, userAgent string) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNoRelease
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: %s", res.Status)
	}
	var body struct {
		Tag         string `json:"tag_name"`
		URL         string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	if body.Draft || body.Prerelease || !tagRe.MatchString(body.Tag) {
		return nil, ErrNoRelease
	}
	if !strings.HasPrefix(body.URL, "https://github.com/"+Repo+"/") {
		body.URL = "https://github.com/" + Repo + "/releases/tag/" + body.Tag
	}
	return &Release{Version: strings.TrimPrefix(body.Tag, "v"), Tag: body.Tag, URL: body.URL,
		Notes: trimNotes(body.Body), PublishedAt: body.PublishedAt}, nil
}

// ErrNoRelease means there is nothing published to update to.
var ErrNoRelease = errors.New("no release")

// trimNotes keeps the "What's new" part of the release notes, short
// enough for a dialog. Install steps and the changelog link are for the
// release page, not for someone who is about to update.
func trimNotes(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "### Install" || t == "## Install" || strings.HasPrefix(t, "**Full Changelog**") {
			break
		}
		if strings.EqualFold(t, "## What's new") {
			continue
		}
		out = append(out, line)
	}
	s = strings.TrimSpace(strings.Join(out, "\n"))
	if r := []rune(s); len(r) > 2000 {
		s = string(r[:2000]) + "…"
	}
	return s
}

// Newer reports whether latest is a later version than current.
// A build like 0.1.0-dev is older than 0.1.0.
func Newer(current, latest string) bool {
	a, okA := parse(current)
	b, okB := parse(latest)
	if !okA || !okB {
		return false
	}
	for i := 0; i < 3; i++ {
		if a.n[i] != b.n[i] {
			return b.n[i] > a.n[i]
		}
	}
	switch {
	case a.pre == b.pre:
		return false
	case a.pre == "":
		return false
	case b.pre == "":
		return true
	}
	return comparePre(a.pre, b.pre) < 0
}

// Valid reports whether v looks like a release version.
func Valid(v string) bool { return tagRe.MatchString(v) }

type version struct {
	n   [3]int
	pre string
}

func parse(v string) (version, bool) {
	m := tagRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return version{}, false
	}
	var out version
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return version{}, false
		}
		out.n[i] = n
	}
	out.pre = m[4]
	return out, true
}

func comparePre(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		switch {
		case ea == nil && eb == nil && na != nb:
			if na < nb {
				return -1
			}
			return 1
		case ea == nil && eb != nil:
			return -1
		case ea != nil && eb == nil:
			return 1
		case pa[i] != pb[i]:
			return strings.Compare(pa[i], pb[i])
		}
	}
	return len(pa) - len(pb)
}

// Method says how this copy of Hantra updates itself.
type Method string

const (
	MacApp    Method = "macApp"    // replace Hantra.app from the .dmg
	Installer Method = "installer" // run the Windows setup silently
	AppImage  Method = "appImage"  // replace the AppImage file
	Binary    Method = "binary"    // replace the headless binary
	Manual    Method = ""          // .deb, .rpm or a development build
)

// Plan is how and with which release file this copy updates.
type Plan struct {
	Method Method
	Asset  string
	Target string // the file or bundle that gets replaced
}

// PlanFor works out the plan for the running executable.
func PlanFor(headless bool) Plan {
	exe, err := os.Executable()
	if err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
	}
	return plan(runtime.GOOS, runtime.GOARCH, headless, exe, os.Getenv("APPIMAGE"))
}

func plan(goos, goarch string, headless bool, exe, appImage string) Plan {
	if exe == "" {
		return Plan{}
	}
	if headless {
		ext := ".tar.gz"
		if goos == "windows" {
			ext = ".zip"
		}
		return Plan{Method: Binary, Asset: "hantra-server-" + goos + "-" + goarch + ext, Target: exe}
	}
	switch goos {
	case "darwin":
		if i := strings.Index(exe, ".app/Contents/MacOS/"); i > 0 {
			return Plan{Method: MacApp, Asset: "Hantra-macos-universal.dmg", Target: exe[:i+4]}
		}
	case "windows":
		return Plan{Method: Installer, Asset: "Hantra-windows-amd64-setup.exe", Target: exe}
	case "linux":
		// A Linux path, checked the same way on whatever runs the tests.
		if strings.HasPrefix(appImage, "/") {
			return Plan{Method: AppImage, Asset: "Hantra-linux-" + goarch + ".AppImage", Target: appImage}
		}
	}
	return Plan{}
}

// Progress reports bytes downloaded so far and the total, or -1.
type Progress func(done, total int64)

// Fetch downloads the release file into dir and checks it against the
// release's SHA256SUMS. A file that doesn't match is deleted.
func Fetch(ctx context.Context, rel *Release, asset, dir, userAgent string, progress Progress) (string, error) {
	if !tagRe.MatchString(rel.Tag) || strings.ContainsAny(asset, `/\`) || asset == "" {
		return "", fmt.Errorf("bad release file")
	}
	base := downloadBase + "/" + Repo + "/releases/download/" + rel.Tag + "/"
	sums := filepath.Join(dir, "SHA256SUMS")
	if err := get(ctx, base+"SHA256SUMS", sums, 1<<20, userAgent, nil); err != nil {
		return "", err
	}
	want, err := sumFor(sums, asset)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, asset)
	if err := get(ctx, base+asset, dest, 1<<30, userAgent, progress); err != nil {
		return "", err
	}
	got, err := fileSum(dest)
	if err != nil {
		return "", err
	}
	if got != want {
		_ = os.Remove(dest)
		return "", ErrChecksum
	}
	return dest, nil
}

// ErrChecksum means the download doesn't match SHA256SUMS.
var ErrChecksum = errors.New("checksum mismatch")

func get(ctx context.Context, url, dest string, max int64, userAgent string, progress Progress) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", filepath.Base(dest), res.Status)
	}
	if res.ContentLength > max {
		return fmt.Errorf("download %s: too large", filepath.Base(dest))
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var w io.Writer = f
	if progress != nil {
		w = &counter{w: f, total: res.ContentLength, fn: progress}
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = fmt.Errorf("download %s: too large", filepath.Base(dest))
	}
	if err != nil {
		_ = os.Remove(dest)
	}
	return err
}

type counter struct {
	w     io.Writer
	done  int64
	total int64
	last  time.Time
	fn    Progress
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.done += int64(n)
	if time.Since(c.last) > 200*time.Millisecond || c.done == c.total {
		c.last = time.Now()
		c.fn(c.done, c.total)
	}
	return n, err
}

func sumFor(path, asset string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset && len(fields[0]) == 64 {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("%s is not listed in SHA256SUMS", asset)
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
