package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xssh "golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/vault"
)

func hostKey(t *testing.T) string {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := xssh.NewSignerFromKey(priv)
	return strings.TrimSpace(string(xssh.MarshalAuthorizedKey(s.PublicKey())))
}

func blocked(err error) bool { return err != nil && apperr.From(err).Code == apperr.PortalBlocked }

func TestPortalGuard(t *testing.T) {
	c, err := core.New(t.TempDir(), vault.NewMemKeyring(), events.Func(func(string, any) {}))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Vault.Init("passphrase", "a long vault passphrase"); err != nil {
		t.Fatal(err)
	}
	b := New(c, nil)
	ctx := context.Background()

	srv, err := c.CreateServer(ctx, core.ServerInput{Name: "prod", Host: "203.0.113.5", Port: 22, User: "root", AuthMethod: "generate", HostKey: hostKey(t)})
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.CreateServer(ctx, core.ServerInput{Name: "other", Host: "203.0.113.6", Port: 22, User: "root", AuthMethod: "generate", HostKey: hostKey(t)})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("hi"), 0o644)
	pv, err := c.CreateProject(ctx, core.ProjectInput{Name: "site", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080, ServerID: srv.ID})
	if err != nil {
		t.Fatal(err)
	}

	loose, err := c.CreateProject(ctx, core.ProjectInput{Name: "loose", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	withSecret, err := c.CreateProject(ctx, core.ProjectInput{Name: "kept", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	withSecret.Target.SecretKeys = []string{"API_KEY"}
	if err := c.DB.SaveTarget(withSecret.Target); err != nil {
		t.Fatal(err)
	}

	same := core.ProjectUpdate{Name: "site renamed", LocalPath: pv.LocalPath, ServerID: srv.ID}
	cases := []struct {
		name    string
		method  string
		args    []any
		blocked bool
	}{
		{"folder project", "Projects.Create", []any{core.ProjectInput{SourceType: "local", LocalPath: "/home/me/.ssh"}}, true},
		{"git project", "Projects.Create", []any{core.ProjectInput{SourceType: "git"}}, false},
		{"image project", "Projects.Create", []any{core.ProjectInput{SourceType: "image"}}, false},
		{"unknown source", "Projects.Create", []any{core.ProjectInput{SourceType: ""}}, true},
		{"rename only", "Projects.Update", []any{pv.ID, same}, false},
		{"new folder", "Projects.Update", []any{pv.ID, core.ProjectUpdate{LocalPath: "/etc", ServerID: srv.ID}}, true},
		{"move to another server", "Projects.Update", []any{pv.ID, core.ProjectUpdate{LocalPath: pv.LocalPath, ServerID: other.ID}}, true},
		{"first server, no secrets yet", "Projects.Update", []any{loose.ID, core.ProjectUpdate{Name: "loose", LocalPath: dir, ServerID: other.ID}}, false},
		{"first server, secrets stored", "Projects.Update", []any{withSecret.ID, core.ProjectUpdate{Name: "kept", LocalPath: dir, ServerID: other.ID}}, true},
		{"key by path", "Servers.Create", []any{core.ServerInput{KeyPath: "/home/me/.ssh/id_ed25519"}}, true},
		{"key by upload", "Servers.Create", []any{core.ServerInput{KeyData: "-----"}}, false},
		{"git key by path", "Projects.CreateGitKey", []any{core.GitKeyInput{KeyPath: "/home/me/.ssh/id_rsa"}}, true},
		{"server rename", "Servers.Update", []any{srv.ID, core.ServerUpdate{Name: "x", Host: srv.Host, Port: srv.Port, User: srv.User}}, false},
		{"server new host", "Servers.Update", []any{srv.ID, core.ServerUpdate{Name: "x", Host: "198.51.100.66", Port: srv.Port, User: srv.User}}, true},
		{"server new user", "Servers.Update", []any{srv.ID, core.ServerUpdate{Name: "x", Host: srv.Host, Port: srv.Port, User: "deploy"}}, true},
		{"vault setup again", "Vault.Setup", []any{"passphrase", "another one please"}, true},
	}
	for _, tc := range cases {
		err := b.PortalGuard(tc.method, tc.args)
		if blocked(err) != tc.blocked {
			t.Errorf("%s: got %v, want blocked=%v", tc.name, err, tc.blocked)
		}
	}

	// Pinning a git host is fine once; replacing the pin is not.
	k1, k2 := hostKey(t), hostKey(t)
	if err := b.PortalGuard("Projects.TrustGitHost", []any{"git.example.com", k1}); err != nil {
		t.Fatal(err)
	}
	if err := c.TrustGitHost("git.example.com", k1); err != nil {
		t.Fatal(err)
	}
	if !blocked(b.PortalGuard("Projects.TrustGitHost", []any{"git.example.com", k2})) {
		t.Fatal("replacing a pinned git host key must be blocked")
	}
}
