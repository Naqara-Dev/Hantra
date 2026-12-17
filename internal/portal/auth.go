package portal

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"hantra/internal/apperr"
	"hantra/internal/validate"
)

// Password rules for the portal. Long enough that the throttle below makes
// guessing hopeless, short enough to type on a phone.
const (
	MinPassword = 10
	MaxPassword = 256
)

// Argon2id parameters. One check costs ~60 ms and 64 MiB, and checks run
// one at a time, so a guesser gets a handful of tries per second at most.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
)

// CheckPassword validates a new portal password.
func CheckPassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case strings.TrimSpace(pw) == "":
		return validate.Fail("password", validate.Required)
	case !utf8.ValidString(pw) || strings.ContainsAny(pw, "\x00\r\n"):
		return validate.Fail("password", validate.Format)
	case n < MinPassword:
		return validate.Fail("password", validate.TooShort, "min", strconv.Itoa(MinPassword))
	case n > MaxPassword:
		return validate.Fail("password", validate.TooLong, "max", strconv.Itoa(MaxPassword))
	}
	return nil
}

// HashPassword returns an argon2id PHC string.
func HashPassword(pw string) (string, error) {
	if err := CheckPassword(pw); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword checks pw against a PHC string in constant time. Any
// malformed hash simply fails.
func VerifyPassword(phc, pw string) bool {
	if len(pw) > MaxPassword*4 {
		return false
	}
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	// Refuse silly parameters so a tampered row cannot pin the CPU.
	if m < 8*1024 || m > 512*1024 || t < 1 || t > 10 || p < 1 || p > 16 {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(salt) < 8 || len(want) < 16 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// Session lifetimes.
const (
	idleTimeout = 12 * time.Hour
	maxLifetime = 7 * 24 * time.Hour
	maxSessions = 32
)

type session struct {
	ID      string // short public id, safe to show
	Created time.Time
	Seen    time.Time
	IP      string
	Agent   string
}

// SessionInfo is what Settings shows about a signed in browser.
type SessionInfo struct {
	ID      string `json:"id"`
	IP      string `json:"ip"`
	Agent   string `json:"agent"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
}

type sessions struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[string]*session // key: sha256(token) hex; the token itself is never kept
}

func newSessions() *sessions {
	return &sessions{now: time.Now, m: map[string]*session{}}
}

func tokenKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// create returns a fresh random token for the cookie.
func (s *sessions) create(ip, agent string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.m) >= maxSessions {
		var oldest string
		for k, v := range s.m {
			if oldest == "" || v.Seen.Before(s.m[oldest].Seen) {
				oldest = k
			}
		}
		delete(s.m, oldest)
	}
	key := tokenKey(token)
	s.m[key] = &session{ID: key[:8], Created: now, Seen: now, IP: ip, Agent: shortAgent(agent)}
	return token, nil
}

// valid reports whether token is a live session and refreshes it.
func (s *sessions) valid(token string) bool {
	if token == "" || len(token) > 128 {
		return false
	}
	key := tokenKey(token)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.m[key]
	if !ok {
		return false
	}
	if now.Sub(ss.Seen) > idleTimeout || now.Sub(ss.Created) > maxLifetime {
		delete(s.m, key)
		return false
	}
	ss.Seen = now
	return true
}

func (s *sessions) revoke(token string) {
	s.mu.Lock()
	delete(s.m, tokenKey(token))
	s.mu.Unlock()
}

func (s *sessions) revokeAll() {
	s.mu.Lock()
	s.m = map[string]*session{}
	s.mu.Unlock()
}

func (s *sessions) list() []SessionInfo {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	out := make([]SessionInfo, 0, len(s.m))
	for _, v := range s.m {
		out = append(out, SessionInfo{ID: v.ID, IP: v.IP, Agent: v.Agent, Created: v.Created.UnixMilli(), Seen: v.Seen.UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seen > out[j].Seen })
	return out
}

func (s *sessions) pruneLocked(now time.Time) {
	for k, v := range s.m {
		if now.Sub(v.Seen) > idleTimeout || now.Sub(v.Created) > maxLifetime {
			delete(s.m, k)
		}
	}
}

// shortAgent turns a User-Agent into "Safari on iPhone" style text.
func shortAgent(ua string) string {
	browser := "Browser"
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	osName := ""
	switch {
	case strings.Contains(ua, "iPhone"):
		osName = "iPhone"
	case strings.Contains(ua, "iPad"):
		osName = "iPad"
	case strings.Contains(ua, "Android"):
		osName = "Android"
	case strings.Contains(ua, "Mac OS X"):
		osName = "Mac"
	case strings.Contains(ua, "Windows"):
		osName = "Windows"
	case strings.Contains(ua, "Linux"):
		osName = "Linux"
	}
	if osName == "" {
		return browser
	}
	return browser + " · " + osName
}

// throttle slows password guessing per client address. After a few misses
// the address waits, doubling each time up to 15 minutes.
type throttle struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[string]*strike
}

type strike struct {
	fails int
	until time.Time
	last  time.Time
}

const (
	freeTries   = 5
	maxLockout  = 15 * time.Minute
	maxTracked  = 10000
	forgetAfter = time.Hour
)

func newThrottle() *throttle { return &throttle{now: time.Now, m: map[string]*strike{}} }

// wait returns how long ip must wait before the next try, or 0.
func (t *throttle) wait(ip string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.m[ip]; ok {
		if d := s.until.Sub(t.now()); d > 0 {
			return d
		}
	}
	return 0
}

func (t *throttle) fail(ip string) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.m) > maxTracked {
		for k, v := range t.m {
			if now.Sub(v.last) > forgetAfter {
				delete(t.m, k)
			}
		}
	}
	s, ok := t.m[ip]
	if !ok || now.Sub(s.last) > forgetAfter {
		s = &strike{}
		t.m[ip] = s
	}
	s.fails++
	s.last = now
	if s.fails >= freeTries {
		d := time.Second << min(s.fails-freeTries, 10)
		if d > maxLockout {
			d = maxLockout
		}
		s.until = now.Add(d)
	}
}

func (t *throttle) ok(ip string) {
	t.mu.Lock()
	delete(t.m, ip)
	t.mu.Unlock()
}

func throttled(d time.Duration) error {
	secs := int(d.Round(time.Second) / time.Second)
	if secs < 1 {
		secs = 1
	}
	return apperr.New(apperr.PortalThrottled, "seconds", strconv.Itoa(secs))
}
