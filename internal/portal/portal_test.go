package portal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/vault"
)

const goodPassword = "correct horse battery"

type fakeSvc struct{ calls int }

type In struct {
	Name string `json:"name"`
}

func (f *fakeSvc) Hello(in In) (string, error)              { f.calls++; return "hi " + in.Name, nil }
func (f *fakeSvc) Ctx(ctx context.Context) bool             { return ctx != nil }
func (f *fakeSvc) Fail() error                              { return apperr.New(apperr.Busy) }
func (f *fakeSvc) Boom() error                              { panic("boom") }
func (f *fakeSvc) Nothing()                                 {}
func (f *fakeSvc) PickFolder(string) (string, error)        { return "/etc", nil }
func (f *fakeSvc) SetSetting(key, value string) error       { return nil }
func (f *fakeSvc) RevealSecret(a, b string) (string, error) { return "plain", nil }

func newManager(t *testing.T) (*Manager, *fakeSvc) {
	t.Helper()
	c, err := core.New(t.TempDir(), vault.NewMemKeyring(), events.Func(func(string, any) {}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	assets := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Hantra</title>")}}
	m := New(c, assets, "test")
	f := &fakeSvc{}
	m.Bind(map[string]any{"Fake": f, "System": f, "Projects": f}, func(method string, args []any) error {
		if method == "Fake.Hello" && args[0].(In).Name == "mallory" {
			return apperr.New(apperr.PortalBlocked)
		}
		return nil
	})
	if err := m.SetPassword(goodPassword); err != nil {
		t.Fatal(err)
	}
	return m, f
}

func TestPasswordRules(t *testing.T) {
	for _, pw := range []string{"", "   ", "short", "line\nbreak12345", "nul\x00byte12345", strings.Repeat("a", MaxPassword+1)} {
		if CheckPassword(pw) == nil {
			t.Errorf("%q should be refused", pw)
		}
	}
	if err := CheckPassword("ten chars!"); err != nil {
		t.Fatal(err)
	}
	phc, err := HashPassword(goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(phc, "$argon2id$v=19$") || strings.Contains(phc, goodPassword) {
		t.Fatalf("bad hash %q", phc)
	}
	if !VerifyPassword(phc, goodPassword) || VerifyPassword(phc, goodPassword+" ") || VerifyPassword(phc, "") {
		t.Fatal("verify")
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=65536,t=3,p=2$c2FsdHNhbHQ$aGFzaA",
		"$argon2id$v=19$m=999999999,t=3,p=2$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$!!$!!", strings.Replace(phc, "t=3", "t=99", 1)} {
		if VerifyPassword(bad, goodPassword) {
			t.Errorf("malformed hash accepted: %q", bad)
		}
	}
}

func TestDispatcher(t *testing.T) {
	m, f := newManager(t)
	ctx := context.Background()
	res, err := m.disp.call(ctx, "Fake.Hello", []json.RawMessage{json.RawMessage(`{"name":"ana"}`)})
	if err != nil || res != "hi ana" || f.calls != 1 {
		t.Fatalf("hello: %v %v", res, err)
	}
	if res, err := m.disp.call(ctx, "Fake.Ctx", nil); err != nil || res != true {
		t.Fatalf("ctx: %v %v", res, err)
	}
	if _, err := m.disp.call(ctx, "Fake.Nothing", nil); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []json.RawMessage
		code apperr.Code
	}{
		{"Fake.Missing", nil, apperr.NotFound},
		{"Nope.Hello", nil, apperr.NotFound},
		{"Fake.Hello", nil, apperr.Invalid},
		{"Fake.Hello", []json.RawMessage{json.RawMessage(`1`), json.RawMessage(`2`)}, apperr.Invalid},
		{"Fake.Hello", []json.RawMessage{json.RawMessage(`"not an object"`)}, apperr.Invalid},
		{"Fake.Fail", nil, apperr.Busy},
		{"Fake.Boom", nil, apperr.Unknown},
		{"System.PickFolder", []json.RawMessage{json.RawMessage(`"x"`)}, apperr.PortalBlocked},
		{"Projects.RevealSecret", []json.RawMessage{json.RawMessage(`"t"`), json.RawMessage(`"K"`)}, apperr.PortalBlocked},
		{"System.SetSetting", []json.RawMessage{json.RawMessage(`"mcp_level"`), json.RawMessage(`"deploy"`)}, apperr.PortalBlocked},
		{"Fake.Hello", []json.RawMessage{json.RawMessage(`{"name":"mallory"}`)}, apperr.PortalBlocked},
	}
	for _, c := range cases {
		_, err := m.disp.call(ctx, c.name, c.args)
		if apperr.From(err).Code != c.code {
			t.Errorf("%s: got %v, want %s", c.name, err, c.code)
		}
	}
	if _, err := m.disp.call(ctx, "System.SetSetting", []json.RawMessage{json.RawMessage(`"theme"`), json.RawMessage(`"dark"`)}); err != nil {
		t.Fatalf("ordinary settings stay allowed: %v", err)
	}
}

type client struct {
	t      *testing.T
	srv    *httptest.Server
	cookie *http.Cookie
}

func (c *client) do(method, path, body string, mut ...func(*http.Request)) *http.Response {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.srv.URL+path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Hantra", "1")
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	for _, f := range mut {
		f(req)
	}
	res, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	return res
}

func code(t *testing.T, res *http.Response) apperr.Code {
	t.Helper()
	defer res.Body.Close()
	var e apperr.Error
	_ = json.NewDecoder(res.Body).Decode(&e)
	return e.Code
}

func login(t *testing.T, c *client, pw string) *http.Response {
	b, _ := json.Marshal(map[string]string{"password": pw})
	return c.do(http.MethodPost, "/api/login", string(b))
}

func TestHTTPFlow(t *testing.T) {
	m, _ := newManager(t)
	cfg := &runCfg{addr: "127.0.0.1:0", loopback: true}
	srv := httptest.NewServer(m.handler(cfg))
	defer srv.Close()
	c := &client{t: t, srv: srv}

	// The page itself loads without signing in, with strict headers.
	res := c.do(http.MethodGet, "/", "")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("index: %d %v", res.StatusCode, res.Header)
	}
	res.Body.Close()

	// Nothing behind /api works without a session.
	if res := c.do(http.MethodPost, "/api/call", `{"method":"Fake.Nothing","args":[]}`); res.StatusCode != 401 || code(t, res) != apperr.PortalSignIn {
		t.Fatal("call without session")
	}
	if res := c.do(http.MethodGet, "/api/events", ""); res.StatusCode != 401 {
		t.Fatal("events without session")
	}
	// A forged cookie is no session either.
	c.cookie = &http.Cookie{Name: cookieName(false), Value: "forged"}
	if res := c.do(http.MethodPost, "/api/call", `{"method":"Fake.Nothing","args":[]}`); res.StatusCode != 401 {
		t.Fatal("forged cookie")
	}
	c.cookie = nil

	if res := login(t, c, "wrong password!"); res.StatusCode != 401 || code(t, res) != apperr.PortalBadPassword {
		t.Fatal("wrong password")
	}
	res = login(t, c, goodPassword)
	if res.StatusCode != 204 {
		t.Fatalf("login: %d", res.StatusCode)
	}
	for _, ck := range res.Cookies() {
		if ck.Name == cookieName(false) {
			if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
				t.Fatalf("cookie flags: %+v", ck)
			}
			c.cookie = ck
		}
	}
	if c.cookie == nil {
		t.Fatal("no cookie")
	}

	res = c.do(http.MethodPost, "/api/call", `{"method":"Fake.Hello","args":[{"name":"ana"}]}`)
	var out struct{ Result string }
	_ = json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	if res.StatusCode != 200 || out.Result != "hi ana" {
		t.Fatalf("call: %d %+v", res.StatusCode, out)
	}

	// Cross site writes and foreign hosts are refused even with a session.
	csrf := []func(*http.Request){
		func(r *http.Request) { r.Header.Del("X-Hantra") },
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
	}
	for i, f := range csrf {
		if res := c.do(http.MethodPost, "/api/call", `{"method":"Fake.Nothing","args":[]}`, f); res.StatusCode != 403 {
			t.Errorf("csrf case %d: %d", i, res.StatusCode)
		}
	}
	if res := c.do(http.MethodGet, "/api/session", "", func(r *http.Request) { r.Host = "rebind.evil.example" }); res.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("dns rebinding: %d", res.StatusCode)
	}
	for _, h := range []string{"box.tail1234.ts.net", "evil.example:7420"} {
		if res := c.do(http.MethodGet, "/api/session", "", func(r *http.Request) { r.Host = h }); res.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("host %q allowed", h)
		}
	}
	for _, h := range []string{"localhost:7420", "127.0.0.1:7420", "[::1]:7420", "192.168.1.5:7420"} {
		if res := c.do(http.MethodGet, "/api/session", "", func(r *http.Request) { r.Host = h }); res.StatusCode != 200 {
			t.Errorf("host %s refused", h)
		}
	}
	// Oversized and malformed bodies.
	big := `{"method":"Fake.Hello","args":[{"name":"` + strings.Repeat("a", maxCallBody) + `"}]}`
	if res := c.do(http.MethodPost, "/api/call", big); res.StatusCode != 400 {
		t.Fatalf("big body: %d", res.StatusCode)
	}
	if res := c.do(http.MethodPost, "/api/call", `{"method":`); res.StatusCode != 400 {
		t.Fatal("broken json")
	}
	if res := c.do(http.MethodPost, "/api/call", `{"method":"System.PickFolder","args":["x"]}`); res.StatusCode != 403 {
		t.Fatal("blocked call")
	}

	// Events reach a signed in browser.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	req.AddCookie(c.cookie)
	ev, err := srv.Client().Do(req)
	if err != nil || ev.StatusCode != 200 {
		t.Fatalf("events: %v", err)
	}
	got := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(ev.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				got <- sc.Text()
				return
			}
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		m.Emit("deploy:log", map[string]string{"line": "hello"})
		select {
		case line := <-got:
			if !strings.Contains(line, `"name":"deploy:log"`) || !strings.Contains(line, "hello") {
				t.Fatalf("event: %s", line)
			}
			goto done
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("no event")
		}
	}
done:
	// A new password signs everyone out.
	if err := m.SetPassword("another good one"); err != nil {
		t.Fatal(err)
	}
	if res := c.do(http.MethodPost, "/api/call", `{"method":"Fake.Nothing","args":[]}`); res.StatusCode != 401 {
		t.Fatal("session survived a password change")
	}
}

func TestLogout(t *testing.T) {
	m, _ := newManager(t)
	srv := httptest.NewServer(m.handler(&runCfg{loopback: true}))
	defer srv.Close()
	c := &client{t: t, srv: srv}
	res := login(t, c, goodPassword)
	c.cookie = res.Cookies()[0]
	if res := c.do(http.MethodPost, "/api/logout", "{}"); res.StatusCode != 204 {
		t.Fatal("logout")
	}
	if res := c.do(http.MethodPost, "/api/call", `{"method":"Fake.Nothing","args":[]}`); res.StatusCode != 401 {
		t.Fatal("session survived logout")
	}
}

func TestThrottle(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	th := newThrottle()
	th.now = func() time.Time { return now }
	for range freeTries - 1 {
		th.fail("1.2.3.4")
	}
	if th.wait("1.2.3.4") != 0 {
		t.Fatal("locked too early")
	}
	th.fail("1.2.3.4")
	if th.wait("1.2.3.4") == 0 || th.wait("5.6.7.8") != 0 {
		t.Fatal("lock is per address")
	}
	for range 40 {
		th.fail("1.2.3.4")
	}
	if d := th.wait("1.2.3.4"); d > maxLockout {
		t.Fatalf("lockout capped: %v", d)
	}
	th.ok("1.2.3.4")
	if th.wait("1.2.3.4") != 0 {
		t.Fatal("success clears")
	}
	var e *apperr.Error
	if !errors.As(throttled(1500*time.Millisecond), &e) || e.Params["seconds"] != "2" {
		t.Fatal("throttled params")
	}
}

func TestThrottledLoginOverHTTP(t *testing.T) {
	m, _ := newManager(t)
	srv := httptest.NewServer(m.handler(&runCfg{loopback: true}))
	defer srv.Close()
	c := &client{t: t, srv: srv}
	for range freeTries {
		login(t, c, "wrong password!").Body.Close()
	}
	// Even the right password waits once the address is locked.
	if res := login(t, c, goodPassword); res.StatusCode != 429 || code(t, res) != apperr.PortalThrottled {
		t.Fatal("not throttled")
	}
}

func TestSessionsExpire(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := newSessions()
	s.now = func() time.Time { return now }
	tok, _ := s.create("1.1.1.1", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1")
	if !s.valid(tok) || s.valid(tok+"x") || s.valid("") {
		t.Fatal("valid")
	}
	if l := s.list(); len(l) != 1 || l[0].Agent != "Safari · iPhone" || strings.Contains(l[0].ID, tok) {
		t.Fatalf("list: %+v", l)
	}
	now = now.Add(idleTimeout + time.Minute)
	if s.valid(tok) {
		t.Fatal("idle session survived")
	}
	// Activity keeps a session alive, but never past the hard limit.
	tok, _ = s.create("1.1.1.1", "")
	for i := 0; i < 20; i++ {
		now = now.Add(10 * time.Hour)
		if i < 16 && !s.valid(tok) {
			t.Fatalf("active session dropped at %d", i)
		}
	}
	if s.valid(tok) {
		t.Fatal("session outlived max lifetime")
	}
	for range maxSessions + 5 {
		_, _ = s.create("1.1.1.1", "")
	}
	if len(s.list()) > maxSessions {
		t.Fatal("too many sessions")
	}
}

func TestConfigure(t *testing.T) {
	m, _ := newManager(t)
	bad := []Input{
		{Enabled: true, Reach: "planet", Port: 7420},
		{Enabled: true, Reach: ReachLocal, Port: 80},
		{Enabled: true, Reach: ReachLocal, Port: 70000},
		{Enabled: true, Reach: ReachLocal, Port: 7420, Hosts: "bad host!"},
		{Enabled: true, Reach: ReachLocal, Port: 7420, Hosts: "a.b,c.d,e.f,g.h,i.j,k.l,m.n,o.p,q.r,s.t,u.v"},
	}
	for _, in := range bad {
		if _, err := m.Configure(in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
	st, err := m.Configure(Input{Enabled: true, Reach: ReachLocal, Port: freePort(t), Hosts: "Hantra.Example.com, hantra.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if !st.Running || st.Hosts != "hantra.example.com" || len(st.URLs) != 2 || !strings.HasPrefix(st.URLs[0], "http://localhost:") {
		t.Fatalf("status: %+v", st)
	}
	res, err := http.Get(st.URLs[0] + "/api/session")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("live portal: %v", err)
	}
	// Turning it off closes the port.
	url := st.URLs[0]
	if st, _ = m.Configure(Input{Enabled: false, Reach: ReachLocal, Port: st.Port}); st.Running {
		t.Fatal("still running")
	}
	if _, err := http.Get(url + "/api/session"); err == nil {
		t.Fatal("port still open")
	}
}

func TestNoPasswordNoPortal(t *testing.T) {
	c, err := core.New(t.TempDir(), vault.NewMemKeyring(), events.Func(func(string, any) {}))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m := New(c, fstest.MapFS{}, "test")
	if _, err := m.Configure(Input{Enabled: true, Reach: ReachLocal, Port: DefaultPort}); apperr.From(err).Code != apperr.PortalNoPassword {
		t.Fatalf("got %v", err)
	}
	if err := m.Start(Options{Addr: "127.0.0.1:0"}); apperr.From(err).Code != apperr.PortalNoPassword {
		t.Fatalf("serve without password: %v", err)
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestErrorsHideDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	writeErr(rec, apperr.Wrap(apperr.BuildFailed, errors.New("token=abc123 leaked"), "step", "build"))
	body := rec.Body.String()
	if strings.Contains(body, "abc123") || !strings.Contains(body, "BUILD_FAILED") || !strings.Contains(body, "build") {
		t.Fatalf("body: %s", body)
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct{ remote, xff, want string }{
		{"203.0.113.9:5000", "", "203.0.113.9"},
		{"203.0.113.9:5000", "1.2.3.4", "203.0.113.9"}, // not from a local proxy: header ignored
		{"127.0.0.1:5000", "6.6.6.6, 198.51.100.7", "198.51.100.7"},
		{"[2001:db8:1:2:3:4:5:6]:5000", "", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:ffff:4:5:6]:5000", "", "2001:db8:1:2::/64"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%s %s: got %s want %s", c.remote, c.xff, got, c.want)
		}
	}
}

// A burst of parallel guesses from one address cannot outrun the throttle.
func TestParallelGuessesAreLimited(t *testing.T) {
	m, _ := newManager(t)
	srv := httptest.NewServer(m.handler(&runCfg{loopback: true}))
	defer srv.Close()
	c := &client{t: t, srv: srv}
	codes := make(chan int, 40)
	for range 40 {
		go func() {
			res := login(t, c, "wrong password!")
			res.Body.Close()
			codes <- res.StatusCode
		}()
	}
	checked := 0
	for range 40 {
		if <-codes == http.StatusUnauthorized {
			checked++
		}
	}
	if checked > freeTries {
		t.Fatalf("%d guesses were checked, want at most %d", checked, freeTries)
	}
}
