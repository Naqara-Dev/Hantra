package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hantra/internal/apperr"
)

type fake struct {
	level    string
	approve  error
	deployed []string
	asked    []string
}

func (f *fake) Level() string { return f.level }
func (f *fake) Projects() (any, error) {
	return map[string]any{"projects": []any{map[string]any{"name": "Toko"}}}, nil
}
func (f *fake) Project(ref string) (any, error) {
	return nil, apperr.New(apperr.NotFound, "what", "project", "name", ref)
}
func (f *fake) Servers() (any, error)                           { return map[string]any{"servers": []any{}}, nil }
func (f *fake) TestServer(context.Context, string) (any, error) { return map[string]any{}, nil }
func (f *fake) Readiness(context.Context, string) (any, error) {
	return map[string]any{"ready": true}, nil
}
func (f *fake) Runs(string, int) (any, error)        { return map[string]any{"runs": []any{}}, nil }
func (f *fake) Run(string) (any, error)              { return map[string]any{}, nil }
func (f *fake) RunLog(string, int) ([]string, error) { return []string{"a"}, nil }
func (f *fake) Approve(_ context.Context, client, action, project, _ string) error {
	f.asked = append(f.asked, client+"|"+action+"|"+project)
	return f.approve
}
func (f *fake) Deploy(_ context.Context, p string) (any, error) {
	f.deployed = append(f.deployed, p)
	return map[string]any{"runId": "r1"}, nil
}
func (f *fake) Rollback(context.Context, string, string) (any, error) { return map[string]any{}, nil }
func (f *fake) Restart(context.Context, string) (any, error)          { return map[string]any{}, nil }

const metaModern = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"Claude Code"},"io.modelcontextprotocol/clientCapabilities":{}}`

func call(t *testing.T, s *Session, line string) map[string]any {
	t.Helper()
	out := s.Handle(context.Background(), []byte(line))
	if out == nil {
		return nil
	}
	if bytes.Contains(out, []byte("\n")) {
		t.Fatal("stdio messages must not contain newlines")
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func errCode(m map[string]any) int {
	e, _ := m["error"].(map[string]any)
	if e == nil {
		return 0
	}
	return int(e["code"].(float64))
}

func toolNames(m map[string]any) []string {
	var out []string
	for _, x := range m["result"].(map[string]any)["tools"].([]any) {
		out = append(out, x.(map[string]any)["name"].(string))
	}
	return out
}

func TestModernHandshake(t *testing.T) {
	s := NewSession(&fake{level: LevelRead}, "0.1.0")
	d := call(t, s, `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+metaModern+`}}`)
	res := d["result"].(map[string]any)
	if res["supportedVersions"].([]any)[0] != "2026-07-28" || res["capabilities"] == nil {
		t.Fatalf("discover: %v", d)
	}
	// Missing or unknown versions are rejected the way the spec says.
	if c := errCode(call(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)); c != -32602 {
		t.Fatalf("missing meta: %d", c)
	}
	m := call(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`)
	if errCode(m) != -32022 {
		t.Fatalf("bad version: %v", m)
	}
}

func TestLegacyHandshake(t *testing.T) {
	s := NewSession(&fake{level: LevelRead}, "0.1.0")
	m := call(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"Cursor","version":"1"}}}`)
	if m["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("init: %v", m)
	}
	if call(t, s, `{"jsonrpc":"2.0","method":"notifications/initialized"}`) != nil {
		t.Fatal("notifications get no reply")
	}
	if errCode(call(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)) != 0 {
		t.Fatal("legacy session needs no _meta")
	}
	// Unknown versions fall back to ours.
	s2 := NewSession(&fake{level: LevelRead}, "0.1.0")
	m = call(t, s2, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}`)
	if m["result"].(map[string]any)["protocolVersion"] != legacyVersions[0] {
		t.Fatalf("fallback: %v", m)
	}
}

func TestMalformed(t *testing.T) {
	s := NewSession(&fake{level: LevelRead}, "x")
	for _, line := range []string{`{`, `[]`, `{"jsonrpc":"1.0","id":1,"method":"ping"}`, `{"jsonrpc":"2.0","id":1}`} {
		if c := errCode(call(t, s, line)); c != -32700 {
			t.Fatalf("%s: %d", line, c)
		}
	}
	if c := errCode(call(t, s, `{"jsonrpc":"2.0","id":1,"method":"nope","params":{`+metaModern+`}}`)); c != -32601 {
		t.Fatalf("unknown method: %d", c)
	}
	if c := errCode(call(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":"x"}`)); c != -32602 {
		t.Fatalf("bad params: %d", c)
	}
}

func callTool(t *testing.T, s *Session, name, args string) (map[string]any, string) {
	m := call(t, s, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{`+metaModern+`,"name":"`+name+`","arguments":`+args+`}}`)
	res := m["result"].(map[string]any)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	return res, text
}

func TestAccessLevels(t *testing.T) {
	f := &fake{level: LevelOff}
	s := NewSession(f, "x")
	list := call(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+metaModern+`}}`)
	if len(toolNames(list)) != 0 {
		t.Fatal("off lists no tools")
	}
	if res, text := callTool(t, s, "list_projects", `{}`); res["isError"] != true || !strings.Contains(text, "turned off") {
		t.Fatalf("off: %s", text)
	}

	f.level = LevelRead
	names := toolNames(call(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+metaModern+`}}`))
	for _, n := range names {
		if n == "deploy" || n == "rollback" || n == "restart" {
			t.Fatalf("read level lists %s", n)
		}
	}
	if res, _ := callTool(t, s, "deploy", `{"project":"Toko"}`); res["isError"] != true || len(f.deployed) != 0 {
		t.Fatal("read level must not deploy")
	}

	f.level = LevelDeploy
	if len(toolNames(call(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+metaModern+`}}`))) != len(tools) {
		t.Fatal("deploy level lists every tool")
	}
	if res, _ := callTool(t, s, "deploy", `{"project":"Toko"}`); res["isError"] != false || len(f.deployed) != 1 || f.asked[0] != "Claude Code|deploy|Toko" {
		t.Fatalf("deploy: %v %v", f.deployed, f.asked)
	}
	f.approve = ErrDenied
	if res, text := callTool(t, s, "deploy", `{"project":"Toko"}`); res["isError"] != true || len(f.deployed) != 1 || !strings.Contains(text, "declined") {
		t.Fatalf("denied deploy ran: %s", text)
	}
}

func TestToolArguments(t *testing.T) {
	s := NewSession(&fake{level: LevelDeploy}, "x")
	cases := map[string]string{
		`{}`:               "Missing required argument",
		`{"project":"  "}`: "Missing required argument",
		`{"project":5}`:    "Missing required argument",
		`"text"`:           "JSON object",
	}
	for args, want := range cases {
		if _, text := callTool(t, s, "get_project", args); !strings.Contains(text, want) {
			t.Errorf("%s: %s", args, text)
		}
	}
	if _, text := callTool(t, s, "nope", `{}`); !strings.Contains(text, "Unknown tool") {
		t.Fatal(text)
	}
	// Core errors keep their code, params and a hint.
	if _, text := callTool(t, s, "get_project", `{"project":"Ghost"}`); !strings.Contains(text, "NOT_FOUND (name=Ghost, what=project)") {
		t.Fatal(text)
	}
	if !strings.Contains(errorText(errors.New("plain")), "plain") {
		t.Fatal("plain errors pass through")
	}
}

func TestBridgeWithoutApp(t *testing.T) {
	dir := t.TempDir()
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	var out bytes.Buffer
	launched := false
	if err := Bridge(dir, in, &out, func() error { launched = true; return errors.New("no app") }); err != nil {
		t.Fatal(err)
	}
	if !launched || strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "not running") {
		t.Fatalf("bridge: %q", out.String())
	}
}

func TestSocketRoundTrip(t *testing.T) {
	dir, err := os.MkdirTemp(shortTempRoot(), "hmcp") // unix socket paths must be short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// Windows has no mode bits on sockets; the user-only ACL of the data
	// folder (%APPDATA%\Hantra) protects it there.
	if fi, err := os.Stat(filepath.Join(dir, SocketName)); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket perms: %v %v", fi.Mode(), err)
	}
	if _, err := Listen(dir); err == nil {
		t.Fatal("second listener must fail while the first is alive")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Accept(ctx, l, &fake{level: LevelRead}, "x")

	pr, pw := ioPipe()
	var out safeBuf
	done := make(chan error, 1)
	go func() { done <- Bridge(dir, pr, &out, nil) }()
	_, _ = pw.Write([]byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{` + metaModern + `,"name":"list_projects","arguments":{}}}` + "\n"))
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(out.String(), "Toko") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	pw.Close()
	if !strings.Contains(out.String(), `"id":7`) || !strings.Contains(out.String(), "Toko") {
		t.Fatalf("round trip: %q", out.String())
	}
}

// shortTempRoot keeps unix socket paths short; Windows has no /tmp.
func shortTempRoot() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	return "/tmp"
}
