package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/mcp"
)

type capture struct {
	mu     sync.Mutex
	events map[string][]any
}

func (c *capture) Emit(name string, data any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.events == nil {
		c.events = map[string][]any{}
	}
	c.events[name] = append(c.events[name], data)
}

func (c *capture) last(name string) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	if l := c.events[name]; len(l) > 0 {
		return l[len(l)-1]
	}
	return nil
}

func TestMCPNeverShowsSecrets(t *testing.T) {
	c := newCore(t)
	pv := newProject(t, c, "Toko Kopi")
	if _, err := c.SaveEnv(pv.Target.ID, EnvInput{
		Clear:   []EnvVar{{Key: "NODE_ENV", Value: "production-value-xyz"}},
		Secrets: []SecretInput{{Key: "API_TOKEN", Value: "tok_live_supersecret"}},
	}); err != nil {
		t.Fatal(err)
	}
	a := &mcpAPI{c: c}
	for _, ref := range []string{"toko kopi", pv.ID} {
		got, err := a.Project(ref)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(got)
		if strings.Contains(string(b), "supersecret") || strings.Contains(string(b), "production-value-xyz") {
			t.Fatalf("value leaked: %s", b)
		}
		if !strings.Contains(string(b), "API_TOKEN") || !strings.Contains(string(b), "NODE_ENV") {
			t.Fatalf("names missing: %s", b)
		}
	}
	if _, err := a.Project("nope"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("unknown: %v", err)
	}
	// No server yet: deploy is refused with a clear code, nothing starts.
	if _, err := a.Deploy(context.Background(), pv.ID); !apperr.Is(err, apperr.ServerNotReady) {
		t.Fatalf("deploy without server: %v", err)
	}
	servers, _ := a.Servers()
	b, _ := json.Marshal(servers)
	if strings.Contains(string(b), "PRIVATE") {
		t.Fatal("server info must not carry keys")
	}
}

func TestMCPApproval(t *testing.T) {
	c := newCore(t)
	ev := &capture{}
	c.Events = ev
	pv := newProject(t, c, "Site")
	a := &mcpAPI{c: c}

	// Default asks; the user's answer decides.
	prev := ""
	for _, allow := range []bool{true, false} {
		done := make(chan error, 1)
		go func() { done <- a.Approve(context.Background(), "Claude Code", "deploy", pv.ID, "") }()
		var req MCPApproval
		for i := 0; i < 200; i++ {
			if r, ok := ev.last("mcp:approval").(MCPApproval); ok && r.ID != prev {
				req = r
				prev = r.ID
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if req.ID == "" || req.Client != "Claude Code" || req.Project != "Site" {
			t.Fatalf("approval event: %+v", req)
		}
		c.AnswerMCP(req.ID, allow)
		err := <-done
		if allow && err != nil || !allow && err != mcp.ErrDenied {
			t.Fatalf("allow=%v err=%v", allow, err)
		}
		c.AnswerMCP(req.ID, true) // a second click is ignored
	}

	// A cancelled request stops waiting and tells the UI to close the dialog.
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	if err := a.Approve(ctx, "", "restart", pv.ID, ""); err == nil {
		t.Fatal("cancelled approval must not pass")
	}
	if ev.last("mcp:approval-gone") == nil {
		t.Fatal("dialog close event missing")
	}

	// With confirmation off nothing is asked.
	if err := c.SetSetting("mcp_confirm", "0"); err != nil {
		t.Fatal(err)
	}
	if err := a.Approve(context.Background(), "x", "deploy", pv.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func TestMCPSettings(t *testing.T) {
	c := newCore(t)
	dir, err := os.MkdirTemp(shortTempRoot(), "hcore") // short path for the socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	c.DataDir = dir
	if c.MCPStatus().Level != mcp.LevelOff {
		t.Fatal("off by default")
	}
	for _, bad := range []string{"", "admin", "DEPLOY", "read "} {
		if err := c.SetSetting("mcp_level", bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if err := c.SetSetting("mcp_confirm", "maybe"); err == nil {
		t.Fatal("confirm must be 0 or 1")
	}
	if err := c.SetSetting("mcp_level", "read"); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, mcp.SocketName)
	if !c.MCPStatus().Listening {
		t.Fatal("should listen")
	}
	if _, err := os.Stat(sock); err != nil {
		t.Fatal("socket missing")
	}
	if err := c.SetSetting("mcp_level", "off"); err != nil {
		t.Fatal(err)
	}
	if c.MCPStatus().Listening {
		t.Fatal("should stop")
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatal("socket must be removed when turned off")
	}
}

// shortTempRoot keeps unix socket paths short; Windows has no /tmp.
func shortTempRoot() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	return "/tmp"
}
