// Package validate checks every value that comes from the UI before it is
// stored or handed to SSH, git, Docker or Kamal.
//
// Failures are *apperr.Error with code INVALID_INPUT and the params
// "field" and "reason" (plus "min"/"max" where useful). The frontend turns
// them into a sentence next to the right field.
package validate

import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"hantra/internal/apperr"
)

// Reasons sent to the UI.
const (
	Required      = "required"
	TooLong       = "tooLong"
	TooShort      = "tooShort"
	Format        = "format"
	Range         = "range"
	Reserved      = "reserved"
	Duplicate     = "duplicate"
	Scheme        = "scheme"
	Credentials   = "credentialsInUrl"
	HostMismatch  = "hostMismatch"
	NotFound      = "notFound"
	NotDir        = "notDir"
	TooBroad      = "tooBroad"
	Control       = "controlChars"
	InsecureToken = "insecureToken"
	Whitespace    = "whitespace"
	Mismatch      = "mismatch"
)

// Fail builds the error for field/reason with optional extra params.
func Fail(field, reason string, kv ...string) *apperr.Error {
	return apperr.New(apperr.Invalid, append([]string{"field", field, "reason", reason}, kv...)...)
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\ufeff' {
			return true
		}
	}
	return false
}

// Text checks a free text field such as a display name: trimmed, required,
// printable, at most max characters. It returns the trimmed value.
func Text(field, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Fail(field, Required)
	}
	if !utf8.ValidString(s) || hasControl(s) {
		return "", Fail(field, Control)
	}
	if utf8.RuneCountInString(s) > max {
		return "", Fail(field, TooLong, "max", strconv.Itoa(max))
	}
	return s, nil
}

var labelRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func isHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if !labelRe.MatchString(l) {
			return false
		}
	}
	return true
}

// Host checks an SSH server address: an IP or a hostname, without scheme,
// user, port or path. It returns the normalised host (brackets removed from
// IPv6, lower case, trailing dot removed).
func Host(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Fail(field, Required)
	}
	if hasControl(s) {
		return "", Fail(field, Control)
	}
	if strings.ContainsAny(s, " \t") {
		return "", Fail(field, Whitespace)
	}
	if strings.Contains(s, "://") {
		return "", Fail(field, Scheme)
	}
	if strings.HasPrefix(s, "-") || strings.ContainsAny(s, "/@?#\\'\"`$;&|<>(){}*,") {
		return "", Fail(field, Format)
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	if ip := net.ParseIP(s); ip != nil {
		if ip.IsUnspecified() || ip.IsMulticast() {
			return "", Fail(field, Format)
		}
		return ip.String(), nil
	}
	h := strings.TrimSuffix(strings.ToLower(s), ".")
	if strings.Contains(h, ":") || !isHostname(h) {
		return "", Fail(field, Format)
	}
	// "1.2.3" or "999.1.1.1" look numeric but are not valid IPs.
	last := h[strings.LastIndex(h, ".")+1:]
	if _, err := strconv.Atoi(last); err == nil {
		return "", Fail(field, Format)
	}
	return h, nil
}

// HostPort accepts "host" or "host:port" (used for git hosts).
func HostPort(field, s string) (host string, port int, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0, Fail(field, Required)
	}
	if strings.Contains(s, "://") {
		return "", 0, Fail(field, Scheme)
	}
	h, p := s, ""
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]"); i > 0 {
			h, p = s[:i+1], strings.TrimPrefix(s[i+1:], ":")
		}
	} else if i := strings.LastIndex(s, ":"); i >= 0 && strings.Count(s, ":") == 1 {
		h, p = s[:i], s[i+1:]
	}
	host, err = Host(field, h)
	if err != nil {
		return "", 0, err
	}
	if p != "" {
		port, err = Port(field, p)
		if err != nil {
			return "", 0, err
		}
	}
	return host, port, nil
}

// Port parses and range checks a TCP port.
func Port(field, s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, Fail(field, Required)
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, Fail(field, Format)
	}
	return PortNum(field, n)
}

func PortNum(field string, n int) (int, error) {
	if n < 1 || n > 65535 {
		return 0, Fail(field, Range, "min", "1", "max", "65535")
	}
	return n, nil
}

var userRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9._-]{0,31}$`)

// User checks a Unix login name.
func User(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Fail(field, Required)
	}
	if !userRe.MatchString(s) {
		return "", Fail(field, Format)
	}
	return s, nil
}

// Domain checks an optional public domain for the app. Empty is allowed.
// A pasted URL ("https://example.com/") is reduced to its host.
func Domain(field, s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", nil
	}
	if hasControl(s) {
		return "", Fail(field, Control)
	}
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimPrefix(s, p)
			s = strings.TrimSuffix(s, "/")
		}
	}
	if strings.Contains(s, "://") {
		return "", Fail(field, Scheme)
	}
	if strings.ContainsAny(s, " \t") {
		return "", Fail(field, Whitespace)
	}
	s = strings.TrimSuffix(s, ".")
	if strings.ContainsAny(s, "/:@?#*_") {
		return "", Fail(field, Format)
	}
	if net.ParseIP(s) != nil {
		return "", Fail(field, Format, "hint", "ip")
	}
	for _, r := range s {
		if r > unicode.MaxASCII {
			return "", Fail(field, Format, "hint", "punycode")
		}
	}
	if !strings.Contains(s, ".") || !isHostname(s) {
		return "", Fail(field, Format)
	}
	tld := s[strings.LastIndex(s, ".")+1:]
	if len(tld) < 2 || strings.Trim(tld, "0123456789") == "" {
		return "", Fail(field, Format)
	}
	return s, nil
}

var healthRe = regexp.MustCompile(`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`)

// HealthPath returns a path that starts with "/" or fails.
func HealthPath(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "/", nil
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	if len(s) > 256 {
		return "", Fail(field, TooLong, "max", "256")
	}
	if strings.Contains(s, "//") || strings.Contains(s, "..") || !healthRe.MatchString(s) {
		return "", Fail(field, Format)
	}
	return s, nil
}

var serviceRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ServiceName checks the Kamal service name.
func ServiceName(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Fail(field, Required)
	}
	if !serviceRe.MatchString(s) {
		return "", Fail(field, Format)
	}
	switch s {
	case "kamal", "kamal-proxy", "proxy", "hantra":
		return "", Fail(field, Reserved)
	}
	return s, nil
}

var envRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EnvName checks an environment variable name.
func EnvName(field, s string) error {
	if s == "" {
		return Fail(field, Required)
	}
	if len(s) > 128 {
		return Fail(field, TooLong, "max", "128", "key", s)
	}
	if !envRe.MatchString(s) {
		return Fail(field, Format, "key", s)
	}
	u := strings.ToUpper(s)
	if strings.HasPrefix(u, "HANTRA_") || strings.HasPrefix(u, "KAMAL_") {
		return Fail(field, Reserved, "key", s)
	}
	return nil
}

// MaxEnvValue is the largest value accepted for one variable.
const MaxEnvValue = 64 * 1024

// EnvValue checks a variable value. Multi-line values are fine (keys,
// certificates); NUL bytes are not.
func EnvValue(field, key, v string) error {
	if len(v) > MaxEnvValue {
		return Fail(field, TooLong, "max", "65536", "key", key)
	}
	if strings.ContainsRune(v, 0) || !utf8.ValidString(v) {
		return Fail(field, Control, "key", key)
	}
	return nil
}

// Branch follows git check-ref-format for a branch name.
func Branch(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	bad := len(s) > 255 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") ||
		strings.HasSuffix(s, "/") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, ".lock") ||
		strings.Contains(s, "..") || strings.Contains(s, "//") || strings.Contains(s, "@{") || s == "@" ||
		strings.ContainsAny(s, " ~^:?*[\\") || hasControl(s)
	for _, part := range strings.Split(s, "/") {
		if strings.HasPrefix(part, ".") {
			bad = true
		}
	}
	if bad {
		return "", Fail(field, Format)
	}
	return s, nil
}

// Repo is a parsed git remote.
type Repo struct {
	URL    string // cleaned, without credentials
	Scheme string // https | http | ssh
	Host   string
	Port   int // 0 means the scheme default
	Path   string
}

// HostPort is "host" or "host:port" when the port is not the default.
func (r Repo) HostPort() string {
	if r.Port == 0 {
		return r.Host
	}
	return net.JoinHostPort(r.Host, strconv.Itoa(r.Port))
}

// git remote helpers such as ext::cmd or fd::17
var transportRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*::`)

var scpRe = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([^:/\s]+):(.+)$`)

// RepoURL accepts https://, http://, ssh:// and scp style (git@host:org/repo)
// remotes. It rejects credentials in the URL, local paths and every other
// transport (file, git, ext::, fd::), which git can turn into command
// execution or unauthenticated fetches.
func RepoURL(field, raw string) (Repo, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Repo{}, Fail(field, Required)
	}
	if len(s) > 2048 {
		return Repo{}, Fail(field, TooLong, "max", "2048")
	}
	if hasControl(s) {
		return Repo{}, Fail(field, Control)
	}
	if strings.ContainsAny(s, " \t") {
		return Repo{}, Fail(field, Whitespace)
	}
	if strings.HasPrefix(s, "-") || transportRe.MatchString(s) {
		return Repo{}, Fail(field, Scheme)
	}
	if m := scpRe.FindStringSubmatch(s); m != nil && !strings.Contains(s, "://") {
		host, err := Host(field, m[2])
		if err != nil {
			return Repo{}, err
		}
		path := m[3]
		if strings.HasPrefix(path, "-") || strings.Contains(path, "..") {
			return Repo{}, Fail(field, Format)
		}
		return Repo{URL: m[1] + "@" + host + ":" + path, Scheme: "ssh", Host: host, Path: path}, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Opaque != "" {
		return Repo{}, Fail(field, Format)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https", "http", "ssh":
	case "":
		return Repo{}, Fail(field, Format)
	default:
		return Repo{}, Fail(field, Scheme)
	}
	if u.User != nil {
		if _, has := u.User.Password(); has {
			return Repo{}, Fail(field, Credentials)
		}
		if scheme != "ssh" {
			// A bare token in the user part (https://ghp_xxx@github.com/..)
			// is still a credential.
			if n := u.User.Username(); len(n) >= 20 || strings.HasPrefix(n, "ghp_") || strings.HasPrefix(n, "glpat-") || strings.HasPrefix(n, "github_pat_") {
				return Repo{}, Fail(field, Credentials)
			}
			u.User = nil
		}
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return Repo{}, Fail(field, Format)
	}
	host, err := Host(field, u.Hostname())
	if err != nil {
		return Repo{}, err
	}
	port := 0
	if p := u.Port(); p != "" {
		if port, err = Port(field, p); err != nil {
			return Repo{}, err
		}
	}
	path := strings.TrimPrefix(u.Path, "/")
	if path == "" || strings.Contains(path, "..") || strings.HasPrefix(path, "-") {
		return Repo{}, Fail(field, Format)
	}
	u.Scheme = scheme
	u.Host = host
	if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	if port != 0 {
		u.Host = net.JoinHostPort(host, strconv.Itoa(port))
	}
	return Repo{URL: u.String(), Scheme: scheme, Host: host, Port: port, Path: path}, nil
}

// Token checks an access token: required, one line, no spaces.
func Token(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", Fail(field, Required)
	}
	if len(s) > 4096 {
		return "", Fail(field, TooLong, "max", "4096")
	}
	if hasControl(s) || strings.ContainsAny(s, " \t") {
		return "", Fail(field, Whitespace)
	}
	if len(s) < 8 {
		return "", Fail(field, TooShort, "min", "8")
	}
	return s, nil
}

// Secret checks a one time secret such as a password: required, bounded.
// It is not trimmed, because spaces can be part of a password.
func Secret(field, s string, max int) error {
	if s == "" {
		return Fail(field, Required)
	}
	if len(s) > max {
		return Fail(field, TooLong, "max", strconv.Itoa(max))
	}
	if strings.ContainsRune(s, 0) {
		return Fail(field, Control)
	}
	return nil
}

// Passphrase checks a new vault passphrase.
func Passphrase(field, s string) error {
	if s == "" {
		return Fail(field, Required)
	}
	if utf8.RuneCountInString(s) < 8 {
		return Fail(field, TooShort, "min", "8")
	}
	if len(s) > 1024 {
		return Fail(field, TooLong, "max", "1024")
	}
	if strings.TrimSpace(s) == "" || strings.ContainsRune(s, 0) {
		return Fail(field, Format)
	}
	return nil
}

// ProjectDir checks a local project folder: absolute, existing, a directory,
// and not something as broad as / or the home folder. It returns the clean
// absolute path.
func ProjectDir(field, p string) (string, error) {
	p = ExpandHome(p)
	if p == "" {
		return "", Fail(field, Required)
	}
	if hasControl(p) {
		return "", Fail(field, Control)
	}
	if !filepath.IsAbs(p) {
		return "", Fail(field, Format)
	}
	p = filepath.Clean(p)
	st, err := os.Stat(p)
	if err != nil {
		return "", Fail(field, NotFound, "path", p)
	}
	if !st.IsDir() {
		return "", Fail(field, NotDir, "path", p)
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		if tooBroad(resolved) {
			return "", Fail(field, TooBroad, "path", p)
		}
	}
	if tooBroad(p) {
		return "", Fail(field, TooBroad, "path", p)
	}
	return p, nil
}

func tooBroad(p string) bool {
	if filepath.Dir(p) == p { // "/" or "C:\"
		return true
	}
	home, _ := os.UserHomeDir()
	if home != "" && filepath.Clean(home) == p {
		return true
	}
	for _, d := range []string{"/Users", "/home", "/root", "/etc", "/usr", "/var", "/System", "/Applications", "/tmp", "/private", "/private/tmp", "/opt", "/bin", "/sbin", "/Volumes"} {
		if p == d {
			return true
		}
	}
	if runtime.GOOS == "windows" {
		for _, d := range windowsSystemDirs() {
			if strings.EqualFold(p, d) {
				return true
			}
		}
	}
	return false
}

// windowsSystemDirs are folders that hold Windows or every user's files.
func windowsSystemDirs() []string {
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	out := []string{drive + `\Users`, drive + `\Windows`, drive + `\Program Files`, drive + `\Program Files (x86)`, drive + `\ProgramData`}
	for _, k := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "APPDATA", "LOCALAPPDATA", "PUBLIC"} {
		if v := os.Getenv(k); v != "" {
			out = append(out, filepath.Clean(v))
		}
	}
	return out
}

// File checks a file chosen in a dialog: exists, is a regular file, and is
// no larger than max bytes.
func File(field, p string, max int64) (string, error) {
	p = ExpandHome(p)
	if p == "" {
		return "", Fail(field, Required)
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", Fail(field, NotFound, "path", p)
	}
	if !st.Mode().IsRegular() {
		return "", Fail(field, Format, "path", p)
	}
	if st.Size() > max {
		return "", Fail(field, TooLong, "max", strconv.FormatInt(max, 10))
	}
	return p, nil
}

// OneOf checks that s is one of the allowed values.
func OneOf(field, s string, allowed ...string) error {
	for _, a := range allowed {
		if s == a {
			return nil
		}
	}
	return Fail(field, Format)
}

// ID checks an internal id coming back from the UI.
var idRe = regexp.MustCompile(`^[a-z0-9]{1,64}$`)

func ID(field, s string) error {
	if !idRe.MatchString(s) {
		return Fail(field, Format)
	}
	return nil
}

// Image references, following the Docker reference grammar.
var (
	imgDomainPart = `[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?`
	imgDomain     = `(?:` + imgDomainPart + `(?:\.` + imgDomainPart + `)*|\[[0-9a-fA-F:]+\])(?::[0-9]{1,5})?`
	imgPath       = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`
	imageRe       = regexp.MustCompile(`^(?:(` + imgDomain + `)/)?(` + imgPath + `(?:/` + imgPath + `)*)(?::([A-Za-z0-9_][A-Za-z0-9_.-]{0,127}))?(?:@(sha256:[a-f0-9]{64}|sha512:[a-f0-9]{128}))?$`)
	imgPathOnlyRe = regexp.MustCompile(`^` + imgPath + `$`)
)

// ImageRef checks a prebuilt image such as ghcr.io/org/app:1.2.3 or
// n8nio/n8n@sha256:... and returns it trimmed.
func ImageRef(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", Fail(field, Required)
	case hasControl(s):
		return "", Fail(field, Control)
	case strings.ContainsAny(s, " \t"):
		return "", Fail(field, Whitespace)
	case strings.Contains(s, "://"):
		return "", Fail(field, Format, "hint", "imageScheme")
	case len(s) > 512:
		return "", Fail(field, TooLong, "max", "512")
	}
	if at := strings.Index(s, "@"); at >= 0 && !strings.HasPrefix(s[at+1:], "sha256:") && !strings.HasPrefix(s[at+1:], "sha512:") {
		return "", Fail(field, Format, "hint", "imageCredentials")
	}
	m := imageRe.FindStringSubmatch(s)
	if m == nil {
		return "", Fail(field, Format, "hint", "image")
	}
	domain, path := m[1], m[2]
	// A first part without a dot, a port or "localhost" is a path, not a
	// registry, so it must be lowercase too.
	if domain != "" && !strings.ContainsAny(domain, ".:[") && domain != "localhost" && !imgPathOnlyRe.MatchString(domain) {
		return "", Fail(field, Format, "hint", "image")
	}
	if i := strings.LastIndex(domain, ":"); i > 0 && !strings.HasSuffix(domain, "]") {
		if n, err := strconv.Atoi(domain[i+1:]); err != nil || n < 1 || n > 65535 {
			return "", Fail(field, Format)
		}
	}
	if len(domain)+1+len(path) > 255 {
		return "", Fail(field, TooLong, "max", "255")
	}
	return s, nil
}

// ExpandHome trims p and turns a leading "~" into the user's home folder,
// the way a shell would, so a typed "~/.ssh/id_rsa" works.
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, p[1:])
}
