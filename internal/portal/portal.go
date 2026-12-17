// Package portal serves Hantra's own interface to a browser, so you can
// check and deploy your projects from a phone or another computer.
//
// It reuses the exact services the desktop window calls. Everything behind
// /api needs a signed in session; the password is stored as an argon2id
// hash, sessions live in memory only, and a few actions (file pickers,
// showing secret values, changing remote access itself) stay on the
// computer that runs Hantra.
package portal

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/validate"
)

// Setting keys in the settings table.
const (
	keyEnabled  = "portal_enabled"
	keyReach    = "portal_reach"
	keyPort     = "portal_port"
	keyHosts    = "portal_hosts"
	keyPassword = "portal_password" // argon2id PHC string, never sent to the UI
)

const DefaultPort = 7420

// Reach: who can open the portal.
const (
	ReachLocal   = "local"   // this computer only, plain http on loopback
	ReachNetwork = "network" // other devices on your network or VPN, https
)

// Input is what Settings sends to change the portal.
type Input struct {
	Enabled bool   `json:"enabled"`
	Reach   string `json:"reach"`
	Port    int    `json:"port"`
	Hosts   string `json:"hosts"`
}

// Status is what Settings shows.
type Status struct {
	Enabled     bool          `json:"enabled"`
	Running     bool          `json:"running"`
	Reach       string        `json:"reach"`
	Port        int           `json:"port"`
	Hosts       string        `json:"hosts"`
	URLs        []string      `json:"urls"`
	Fingerprint string        `json:"fingerprint"`
	HasPassword bool          `json:"hasPassword"`
	Sessions    []SessionInfo `json:"sessions"`
	Error       string        `json:"error"`
	Headless    bool          `json:"headless"`
}

// Options fix the portal's address for `hantra serve`.
type Options struct {
	Addr    string   // host:port to listen on
	TLSCert string   // your own certificate (optional)
	TLSKey  string   //
	NoTLS   bool     // plain http off loopback, for use behind a TLS proxy or VPN
	Hosts   []string // extra host names you reach it by
}

type runCfg struct {
	addr     string
	tls      bool
	certFile string
	keyFile  string
	loopback bool
	hosts    []string
}

func (a *runCfg) equal(b *runCfg) bool {
	return a != nil && b != nil && a.addr == b.addr && a.tls == b.tls && a.certFile == b.certFile &&
		a.keyFile == b.keyFile && slices.Equal(a.hosts, b.hosts)
}

// Manager owns the portal's listener, sessions and event stream.
type Manager struct {
	c        *core.Core
	assets   fs.FS
	version  string
	disp     *dispatcher
	sess     *sessions
	thr      *throttle
	hub      *hub
	headless bool

	// Password checks run one at a time; waiting is bounded so a flood
	// cannot hold the owner's sign in forever.
	verify    chan struct{}
	pendingMu sync.Mutex
	pending   map[string]int

	mu      sync.Mutex
	srv     *http.Server
	running *runCfg
	lastErr string
	fp      string
}

// New prepares a portal. assets is the browser build (frontend/dist-portal).
func New(c *core.Core, assets fs.FS, version string) *Manager {
	return &Manager{c: c, assets: assets, version: version, sess: newSessions(), thr: newThrottle(), hub: newHub(),
		disp: newDispatcher(nil, nil), verify: make(chan struct{}, 1), pending: map[string]int{}}
}

// Bind sets the services browsers may call, keyed by service name, and the
// guard that checks their arguments.
func (m *Manager) Bind(services map[string]any, guard Guard) { m.disp = newDispatcher(services, guard) }

// Emit forwards a backend event to every signed in browser.
func (m *Manager) Emit(name string, data any) { m.hub.publish(name, data) }

func (m *Manager) settings() map[string]string {
	all, _ := m.c.DB.Settings()
	if all == nil {
		all = map[string]string{}
	}
	return all
}

var hostRe = regexp.MustCompile(`^(?i)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// parseHosts splits "a.example.com, b.ts.net" into clean names.
func parseHosts(s string) ([]string, error) {
	var out []string
	for _, h := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
		if h == "" {
			continue
		}
		if len(h) > 253 || !hostRe.MatchString(h) {
			return nil, validate.Fail("hosts", validate.Format, "value", h)
		}
		if !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	if len(out) > 10 {
		return nil, validate.Fail("hosts", validate.TooLong, "max", "10")
	}
	return out, nil
}

func (m *Manager) config() (enabled bool, reach string, port int, hosts []string) {
	s := m.settings()
	enabled = s[keyEnabled] == "1"
	reach = s[keyReach]
	if reach != ReachNetwork {
		reach = ReachLocal
	}
	port, err := strconv.Atoi(s[keyPort])
	if err != nil || port < 1024 || port > 65535 {
		port = DefaultPort
	}
	hosts, _ = parseHosts(s[keyHosts])
	return
}

// Configure validates and stores new settings, then applies them.
func (m *Manager) Configure(in Input) (Status, error) {
	if m.headless {
		return m.Status(), apperr.New(apperr.PortalBlocked)
	}
	if in.Reach != ReachLocal && in.Reach != ReachNetwork {
		return m.Status(), validate.Fail("reach", validate.Format)
	}
	if in.Port < 1024 || in.Port > 65535 {
		return m.Status(), validate.Fail("port", validate.Range, "min", "1024", "max", "65535")
	}
	hosts, err := parseHosts(in.Hosts)
	if err != nil {
		return m.Status(), err
	}
	if in.Enabled && m.settings()[keyPassword] == "" {
		return m.Status(), apperr.New(apperr.PortalNoPassword)
	}
	enabled := "0"
	if in.Enabled {
		enabled = "1"
	}
	for k, v := range map[string]string{keyEnabled: enabled, keyReach: in.Reach, keyPort: strconv.Itoa(in.Port),
		keyHosts: strings.Join(hosts, ", ")} {
		if err := m.c.DB.SetSetting(k, v); err != nil {
			return m.Status(), err
		}
	}
	if err := m.Sync(); err != nil {
		return m.Status(), err
	}
	return m.Status(), nil
}

// SetPassword stores a new password and signs every browser out.
func (m *Manager) SetPassword(pw string) error {
	phc, err := HashPassword(pw)
	if err != nil {
		return err
	}
	if err := m.c.DB.SetSetting(keyPassword, phc); err != nil {
		return err
	}
	m.SignOutAll()
	return nil
}

// HasPassword reports whether a portal password is set.
func (m *Manager) HasPassword() bool { return m.settings()[keyPassword] != "" }

// SignOutAll ends every browser session.
func (m *Manager) SignOutAll() {
	m.sess.revokeAll()
	m.hub.closeAll()
}

// Sync starts, restarts or stops the portal to match the settings.
func (m *Manager) Sync() error {
	if m.headless {
		return nil
	}
	enabled, reach, port, hosts := m.config()
	var want *runCfg
	if enabled && m.HasPassword() {
		if reach == ReachNetwork {
			want = &runCfg{addr: ":" + strconv.Itoa(port), tls: true, hosts: hosts}
		} else {
			want = &runCfg{addr: "127.0.0.1:" + strconv.Itoa(port), loopback: true, hosts: hosts}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if want != nil && want.equal(m.running) {
		return nil
	}
	m.stopLocked()
	m.lastErr = ""
	if enabled && !m.HasPassword() {
		m.lastErr = string(apperr.PortalNoPassword)
	}
	if want == nil {
		return nil
	}
	if err := m.startLocked(want); err != nil {
		m.lastErr = string(apperr.From(err).Code)
		return err
	}
	return nil
}

// Start runs the portal with fixed options, for `hantra serve`. Settings
// cannot change them; call Close to stop.
func (m *Manager) Start(o Options) error {
	m.headless = true
	if !m.HasPassword() {
		return apperr.New(apperr.PortalNoPassword)
	}
	host, port, err := net.SplitHostPort(o.Addr)
	if err != nil {
		return validate.Fail("addr", validate.Format)
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return validate.Fail("addr", validate.Format)
	}
	if (o.TLSCert == "") != (o.TLSKey == "") {
		return validate.Fail("tls", validate.Required)
	}
	hosts, err := parseHosts(strings.Join(o.Hosts, ","))
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	cfg := &runCfg{addr: o.Addr, loopback: loopback, hosts: hosts, certFile: o.TLSCert, keyFile: o.TLSKey}
	cfg.tls = o.TLSCert != "" || (!loopback && !o.NoTLS)
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked(cfg)
}

// Close stops the portal.
func (m *Manager) Close() {
	m.mu.Lock()
	m.stopLocked()
	m.mu.Unlock()
}

func (m *Manager) stopLocked() {
	if m.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	m.hub.closeAll()
	_ = m.srv.Shutdown(ctx)
	m.srv, m.running, m.fp = nil, nil, ""
}

func (m *Manager) startLocked(cfg *runCfg) error {
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		_, port, _ := net.SplitHostPort(cfg.addr)
		if errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "address already in use") ||
			strings.Contains(err.Error(), "Only one usage") {
			return apperr.Wrap(apperr.PortalPortBusy, err, "port", port)
		}
		return apperr.Wrap(apperr.PortalPortBusy, err, "port", port)
	}
	srv := &http.Server{
		Handler:           m.handler(cfg),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(io.Discard, "", 0), // TLS handshake noise from scanners
	}
	if cfg.tls {
		var cert tls.Certificate
		var fp string
		if cfg.certFile != "" {
			cert, fp, err = loadPair(cfg.certFile, cfg.keyFile)
		} else {
			cert, fp, err = selfSigned(m.c.DataDir)
		}
		if err != nil {
			ln.Close()
			return apperr.Wrap(apperr.Unknown, err)
		}
		m.fp = fp
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
		ln = tls.NewListener(ln, srv.TLSConfig)
	}
	m.srv, m.running = srv, cfg
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("portal: %v", err)
		}
	}()
	return nil
}

// Status reports the portal for Settings.
func (m *Manager) Status() Status {
	enabled, reach, port, hosts := m.config()
	m.mu.Lock()
	run, lastErr, fp := m.running, m.lastErr, m.fp
	m.mu.Unlock()
	st := Status{Enabled: enabled, Reach: reach, Port: port, Hosts: strings.Join(hosts, ", "), HasPassword: m.HasPassword(),
		Error: lastErr, Headless: m.headless, Fingerprint: fp, Sessions: m.sess.list(), URLs: []string{}}
	if run != nil {
		st.Running = true
		st.URLs = urlsFor(run)
	}
	return st
}

func urlsFor(r *runCfg) []string {
	host, port, _ := net.SplitHostPort(r.addr)
	scheme := "http"
	if r.tls {
		scheme = "https"
	}
	join := func(h string) string { return scheme + "://" + net.JoinHostPort(h, port) }
	var out []string
	for _, h := range r.hosts {
		out = append(out, join(h))
	}
	if r.loopback {
		return append([]string{join("localhost")}, out...)
	}
	if host != "" && host != "0.0.0.0" && host != "::" {
		return append([]string{join(host)}, out...)
	}
	for _, ip := range localIPs() {
		if ip.To4() != nil && len(out) < 6 {
			out = append(out, join(ip.String()))
		}
	}
	return out
}

// HTTP

const (
	maxCallBody  = 4 << 20
	maxLoginBody = 4 << 10
)

func cookieName(tlsOn bool) string {
	if tlsOn {
		return "__Host-hantra"
	}
	return "hantra_session"
}

// clientIP is the address used for throttling. Behind a tunnel on this
// computer every request comes from loopback, so the address the proxy
// appended to X-Forwarded-For is used instead. IPv6 counts per /64, so a
// single client cannot dodge the throttle by rotating addresses.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if p := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); p != nil {
				ip = p
			}
		}
	}
	if ip == nil {
		return host
	}
	if ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	return ip.String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	// Technical details can carry raw command output; they stay on the
	// computer itself.
	full := apperr.From(err)
	e := &apperr.Error{Code: full.Code, Params: full.Params}
	status := http.StatusBadRequest
	switch e.Code {
	case apperr.PortalSignIn, apperr.PortalBadPassword:
		status = http.StatusUnauthorized
	case apperr.PortalThrottled:
		status = http.StatusTooManyRequests
	case apperr.PortalBlocked:
		status = http.StatusForbidden
	case apperr.NotFound:
		if e.Params["what"] == "method" {
			status = http.StatusNotFound
		}
	}
	writeJSON(w, status, e)
}

func (m *Manager) handler(cfg *runCfg) http.Handler {
	mux := http.NewServeMux()
	cookie := cookieName(cfg.tls)
	signedIn := func(r *http.Request) (string, bool) {
		c, err := r.Cookie(cookie)
		if err != nil {
			return "", false
		}
		return c.Value, m.sess.valid(c.Value)
	}

	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		_, ok := signedIn(r)
		writeJSON(w, http.StatusOK, map[string]any{"signedIn": ok, "version": m.version})
	})

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if d := m.thr.wait(ip); d > 0 {
			writeErr(w, throttled(d))
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&body); err != nil {
			writeErr(w, badCall("password"))
			return
		}
		// One attempt in flight per address, and a bounded wait for the
		// single checking slot.
		m.pendingMu.Lock()
		if m.pending[ip] > 0 {
			m.pendingMu.Unlock()
			writeErr(w, throttled(time.Second))
			return
		}
		m.pending[ip]++
		m.pendingMu.Unlock()
		defer func() {
			m.pendingMu.Lock()
			if m.pending[ip]--; m.pending[ip] <= 0 {
				delete(m.pending, ip)
			}
			m.pendingMu.Unlock()
		}()
		select {
		case m.verify <- struct{}{}:
		case <-time.After(5 * time.Second):
			writeErr(w, throttled(5*time.Second))
			return
		case <-r.Context().Done():
			return
		}
		// Checked again inside the slot: a burst that passed the first check
		// together still counts every miss.
		if d := m.thr.wait(ip); d > 0 {
			<-m.verify
			writeErr(w, throttled(d))
			return
		}
		phc := m.settings()[keyPassword]
		start := time.Now()
		ok := phc != "" && VerifyPassword(phc, body.Password)
		if d := 400*time.Millisecond - time.Since(start); d > 0 {
			time.Sleep(d)
		}
		if !ok {
			m.thr.fail(ip)
		}
		<-m.verify
		if !ok {
			log.Printf("portal: failed sign in from %s", ip)
			writeErr(w, apperr.New(apperr.PortalBadPassword))
			return
		}
		m.thr.ok(ip)
		token, err := m.sess.create(ip, r.UserAgent())
		if err != nil {
			writeErr(w, err)
			return
		}
		log.Printf("portal: signed in from %s", ip)
		http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", HttpOnly: true, Secure: cfg.tls,
			SameSite: http.SameSiteStrictMode, MaxAge: int(maxLifetime / time.Second)})
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if token, ok := signedIn(r); ok {
			m.sess.revoke(token)
		}
		http.SetCookie(w, &http.Cookie{Name: cookie, Value: "", Path: "/", HttpOnly: true, Secure: cfg.tls,
			SameSite: http.SameSiteStrictMode, MaxAge: -1})
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/call", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := signedIn(r); !ok {
			writeErr(w, apperr.New(apperr.PortalSignIn))
			return
		}
		var body struct {
			Method string            `json:"method"`
			Args   []json.RawMessage `json:"args"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCallBody))
		if err := dec.Decode(&body); err != nil || len(body.Method) > 64 || len(body.Args) > 8 {
			writeErr(w, badCall("body"))
			return
		}
		res, err := m.disp.call(r.Context(), body.Method, body.Args)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": res})
	})

	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		token, ok := signedIn(r)
		if !ok {
			writeErr(w, apperr.New(apperr.PortalSignIn))
			return
		}
		rc := http.NewResponseController(w)
		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "retry: 2000\n\n")
		_ = rc.Flush()
		ch := m.hub.subscribe()
		defer m.hub.unsubscribe(ch)
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case b, open := <-ch:
				if !open {
					return
				}
				_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, err := w.Write(append(append([]byte("data: "), b...), '\n', '\n')); err != nil {
					return
				}
				_ = rc.Flush()
			case <-tick.C:
				if !m.sess.valid(token) {
					return
				}
				_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
					return
				}
				_ = rc.Flush()
			}
		}
	})

	files := http.FileServerFS(m.assets)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})

	return m.guard(cfg, mux)
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"

// guard adds security headers, refuses foreign Host names on loopback
// (DNS rebinding) and cross site writes.
func (m *Manager) guard(cfg *runCfg, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		if cfg.tls && cfg.certFile != "" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		if !allowedHost(r.Host, cfg.hosts) {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Hantra") != "1" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
				!sameOrigin(r) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// allowedHost blocks DNS rebinding: a browser may only reach the portal by
// an IP address, localhost, this computer's own name, or a name you added.
func allowedHost(hostport string, extra []string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" {
		return false
	}
	if host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		name = strings.ToLower(name)
		if host == name || host == name+".local" || host == strings.TrimSuffix(name, ".local")+".local" {
			return true
		}
	}
	return slices.Contains(extra, host)
}

// sameOrigin rejects requests whose Origin names another site. Browsers
// always send Origin on cross site POSTs.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return r.Header.Get("Sec-Fetch-Site") == "" || r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	i := strings.Index(o, "://")
	return i > 0 && strings.EqualFold(o[i+3:], r.Host)
}
