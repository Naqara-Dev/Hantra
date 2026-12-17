package core

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	xssh "golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/sshx"
	"hantra/internal/store"
)

func wantInvalid(t *testing.T, err error, field, reason string) {
	t.Helper()
	e := apperr.From(err)
	if e == nil || e.Code != apperr.Invalid || e.Params["field"] != field || (reason != "" && e.Params["reason"] != reason) {
		t.Fatalf("want INVALID_INPUT %s/%s, got %+v", field, reason, e)
	}
}

func hostKey(t *testing.T) string {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := xssh.NewSignerFromKey(priv)
	return strings.TrimSpace(string(xssh.MarshalAuthorizedKey(s.PublicKey())))
}

func siteDir(t *testing.T) string {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("hi"), 0o644)
	return dir
}

func newProject(t *testing.T, c *Core, name string) *ProjectView {
	t.Helper()
	pv, err := c.CreateProject(context.Background(), ProjectInput{Name: name, SourceType: "local", LocalPath: siteDir(t), Framework: "static", AppPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	return pv
}

func TestServerInputNegative(t *testing.T) {
	c := newCore(t)
	ctx := context.Background()
	hk := hostKey(t)
	cases := []struct {
		in     ServerInput
		field  string
		reason string
	}{
		{ServerInput{Host: "", HostKey: hk}, "host", "required"},
		{ServerInput{Host: "ssh://1.2.3.4", HostKey: hk}, "host", "scheme"},
		{ServerInput{Host: "root@1.2.3.4", HostKey: hk}, "host", "format"},
		{ServerInput{Host: "-oProxyCommand=id", HostKey: hk}, "host", "format"},
		{ServerInput{Host: "1.2.3.4", Port: 70000, HostKey: hk}, "port", "range"},
		{ServerInput{Host: "1.2.3.4", Port: -1, HostKey: hk}, "port", "range"},
		{ServerInput{Host: "1.2.3.4", User: "-root", HostKey: hk}, "user", "format"},
		{ServerInput{Host: "1.2.3.4", User: "root;id", HostKey: hk}, "user", "format"},
		{ServerInput{Host: "1.2.3.4", Name: strings.Repeat("x", 65), HostKey: hk}, "name", "tooLong"},
		{ServerInput{Host: "1.2.3.4", AuthMethod: "magic", HostKey: hk}, "authMethod", "format"},
		{ServerInput{Host: "1.2.3.4", AuthMethod: "existing", KeyPath: "/nope/key", HostKey: hk}, "keyPath", "notFound"},
		{ServerInput{Host: "1.2.3.4", HostKey: "not a key"}, "hostKey", ""},
	}
	for _, cs := range cases {
		_, err := c.CreateServer(ctx, cs.in)
		wantInvalid(t, err, cs.field, cs.reason)
	}
	if _, err := c.CreateServer(ctx, ServerInput{Host: "1.2.3.4"}); !apperr.Is(err, apperr.HostKeyUnknown) {
		t.Fatalf("missing host key: %v", err)
	}
	// A key file that is too large is refused before it is read.
	big := filepath.Join(t.TempDir(), "big")
	_ = os.WriteFile(big, make([]byte, 70*1024), 0o600)
	_, err := c.CreateServer(ctx, ServerInput{Host: "1.2.3.4", AuthMethod: "existing", KeyPath: big, HostKey: hk})
	wantInvalid(t, err, "keyPath", "tooLong")
	// A file that is not a key.
	junk := filepath.Join(t.TempDir(), "junk")
	_ = os.WriteFile(junk, []byte("hello"), 0o600)
	if _, err := c.CreateServer(ctx, ServerInput{Host: "1.2.3.4", AuthMethod: "existing", KeyPath: junk, HostKey: hk}); !apperr.Is(err, apperr.KeyInvalid) {
		t.Fatalf("junk key: %v", err)
	}

	// Duplicates.
	s, err := c.CreateServer(ctx, ServerInput{Host: "203.0.113.9", HostKey: hk})
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "203.0.113.9" || s.User != "root" || s.Port != 22 {
		t.Fatalf("defaults: %+v", s)
	}
	_, err = c.CreateServer(ctx, ServerInput{Host: "203.0.113.9", HostKey: hk})
	wantInvalid(t, err, "host", "duplicate")
	if _, err := c.CreateServer(ctx, ServerInput{Host: "203.0.113.9", Port: 2222, HostKey: hk}); err != nil {
		t.Fatalf("other port is a different server: %v", err)
	}
	_, err = c.UpdateServer(s.ID, ServerUpdate{Host: "203.0.113.9", Port: 2222, User: "root"})
	wantInvalid(t, err, "host", "duplicate")

	// Install key: empty or absurd password never reaches SSH.
	_, err = c.InstallKey(ctx, s.ID, "")
	wantInvalid(t, err, "password", "required")
	_, err = c.InstallKey(ctx, s.ID, strings.Repeat("p", 2000))
	wantInvalid(t, err, "password", "tooLong")
	if _, err := c.InstallKey(ctx, "missing", "pw"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("unknown server: %v", err)
	}
	_, err = c.TrustHostKey(s.ID, hk+"\nssh-ed25519 AAAA")
	wantInvalid(t, err, "hostKey", "")
}

func TestProjectInputNegative(t *testing.T) {
	c := newCore(t)
	ctx := context.Background()
	dir := siteDir(t)
	file := filepath.Join(dir, "index.html")
	home, _ := os.UserHomeDir()
	base := func() ProjectInput {
		return ProjectInput{Name: "Site", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080}
	}
	cases := []struct {
		mod    func(*ProjectInput)
		field  string
		reason string
	}{
		{func(p *ProjectInput) { p.Name = "  " }, "name", "required"},
		{func(p *ProjectInput) { p.Name = strings.Repeat("n", 65) }, "name", "tooLong"},
		{func(p *ProjectInput) { p.Name = "a\nb" }, "name", "controlChars"},
		{func(p *ProjectInput) { p.AppPort = 0 }, "appPort", "range"},
		{func(p *ProjectInput) { p.AppPort = 65536 }, "appPort", "range"},
		{func(p *ProjectInput) { p.HealthcheckPath = "/a b" }, "healthcheckPath", "format"},
		{func(p *ProjectInput) { p.HealthcheckPath = "/../x" }, "healthcheckPath", "format"},
		{func(p *ProjectInput) { p.Framework = "unknown" }, "framework", "format"},
		{func(p *ProjectInput) { p.Framework = "cobol" }, "framework", "format"},
		{func(p *ProjectInput) { p.Framework = "image" }, "framework", "format"},
		{func(p *ProjectInput) { p.Framework = "dockerfile" }, "framework", "format"},
		{func(p *ProjectInput) { p.SourceType = "image"; p.Image = "" }, "image", "required"},
		{func(p *ProjectInput) { p.SourceType = "image"; p.Image = "Ghcr.io/Org/App" }, "image", "format"},
		{func(p *ProjectInput) { p.SourceType = "image"; p.Image = "https://ghcr.io/org/app" }, "image", "format"},
		{func(p *ProjectInput) { p.SourceType = "image"; p.Image = "user:pw@ghcr.io/org/app" }, "image", "format"},
		{func(p *ProjectInput) { p.SourceType = "image"; p.Image = "app\nRUN curl evil" }, "image", "controlChars"},
		{func(p *ProjectInput) { p.Framework = "node"; p.PackageManager = "npx" }, "packageManager", "format"},
		{func(p *ProjectInput) { p.DockerfileMode = "magic" }, "dockerfileMode", "format"},
		{func(p *ProjectInput) { p.Domain = "https://x.com/path" }, "domain", "format"},
		{func(p *ProjectInput) { p.Domain = "localhost" }, "domain", "format"},
		{func(p *ProjectInput) { p.Domain = "203.0.113.4" }, "domain", "format"},
		{func(p *ProjectInput) { p.ServerID = "nope" }, "serverId", "notFound"},
		{func(p *ProjectInput) { p.SourceType = "ftp" }, "sourceType", ""},
		{func(p *ProjectInput) { p.LocalPath = "" }, "localPath", "required"},
		{func(p *ProjectInput) { p.LocalPath = "relative" }, "localPath", "format"},
		{func(p *ProjectInput) { p.LocalPath = filepath.Join(dir, "missing") }, "localPath", "notFound"},
		{func(p *ProjectInput) { p.LocalPath = file }, "localPath", "notDir"},
		{func(p *ProjectInput) { p.LocalPath = filepath.VolumeName(os.TempDir()) + string(filepath.Separator) }, "localPath", "tooBroad"},
		{func(p *ProjectInput) { p.LocalPath = home }, "localPath", "tooBroad"},
		{func(p *ProjectInput) { p.SourceType = "git"; p.GitURL = "file:///etc" }, "gitUrl", "scheme"},
		{func(p *ProjectInput) { p.SourceType = "git"; p.GitURL = "ext::sh" }, "gitUrl", "scheme"},
		{func(p *ProjectInput) { p.SourceType = "git"; p.GitURL = "https://u:tok@github.com/a/b" }, "gitUrl", "credentialsInUrl"},
		{func(p *ProjectInput) {
			p.SourceType = "git"
			p.GitURL = "https://github.com/a/b"
			p.GitBranch = "--upload-pack=x"
		}, "gitBranch", "format"},
	}
	for i, cs := range cases {
		in := base()
		cs.mod(&in)
		_, err := c.CreateProject(ctx, in)
		if err == nil {
			t.Fatalf("case %d accepted", i)
		}
		wantInvalid(t, err, cs.field, cs.reason)
	}
	// Nothing half created.
	if ps, _ := c.Projects(); len(ps) != 0 {
		t.Fatalf("partial projects: %d", len(ps))
	}
	// Duplicate names and domains.
	in := base()
	in.Domain = "Toko.Example.ID"
	pv, err := c.CreateProject(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Target.Domain != "toko.example.id" || pv.HealthcheckPath != "/" || pv.PackageManager != "" {
		t.Fatalf("normalised: %+v %+v", pv.Project, pv.Target)
	}
	in2 := base()
	in2.Name = "site"
	_, err = c.CreateProject(ctx, in2)
	wantInvalid(t, err, "name", "duplicate")
	in2.Name, in2.Domain = "Other", "toko.example.id"
	_, err = c.CreateProject(ctx, in2)
	wantInvalid(t, err, "domain", "duplicate")

	// Update checks.
	up := ProjectUpdate{Name: "Site", Framework: "static", AppPort: 8080, ServiceName: "Bad Name"}
	_, err = c.UpdateProject(pv.ID, up)
	wantInvalid(t, err, "serviceName", "format")
	up.ServiceName = "kamal-proxy"
	_, err = c.UpdateProject(pv.ID, up)
	wantInvalid(t, err, "serviceName", "reserved")
	up.ServiceName, up.LocalPath = "", filepath.VolumeName(os.TempDir())+string(filepath.Separator)
	_, err = c.UpdateProject(pv.ID, up)
	wantInvalid(t, err, "localPath", "tooBroad")
	if _, err := c.UpdateProject("missing", up); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("missing project: %v", err)
	}
}

func TestServiceNameCollisionOnServer(t *testing.T) {
	c := newCore(t)
	ctx := context.Background()
	s, err := c.CreateServer(ctx, ServerInput{Host: "203.0.113.9", HostKey: hostKey(t)})
	if err != nil {
		t.Fatal(err)
	}
	a := newProject(t, c, "Alpha")
	b := newProject(t, c, "Beta")
	if _, err := c.UpdateProject(a.ID, ProjectUpdate{Name: "Alpha", Framework: "static", AppPort: 8080, ServerID: s.ID, ServiceName: "web"}); err != nil {
		t.Fatal(err)
	}
	_, err = c.UpdateProject(b.ID, ProjectUpdate{Name: "Beta", Framework: "static", AppPort: 8080, ServerID: s.ID, ServiceName: "web"})
	wantInvalid(t, err, "serviceName", "duplicate")
}

func TestSaveEnvNegative(t *testing.T) {
	c := newCore(t)
	tid := newProject(t, c, "Site").Target.ID
	cases := []struct {
		in     EnvInput
		field  string
		reason string
	}{
		{EnvInput{Clear: []EnvVar{{Key: "1BAD", Value: "x"}}}, "envKey", "format"},
		{EnvInput{Clear: []EnvVar{{Key: "A-B", Value: "x"}}}, "envKey", "format"},
		{EnvInput{Clear: []EnvVar{{Key: "HANTRA_SSH_KEY", Value: "x"}}}, "envKey", "reserved"},
		{EnvInput{Clear: []EnvVar{{Key: "KAMAL_X", Value: "x"}}}, "envKey", "reserved"},
		{EnvInput{Clear: []EnvVar{{Key: "", Value: "orphan value"}}}, "envKey", "required"},
		{EnvInput{Clear: []EnvVar{{Key: "A", Value: "1"}, {Key: "A", Value: "2"}}}, "envKey", "duplicate"},
		{EnvInput{Clear: []EnvVar{{Key: "A", Value: "1"}}, Secrets: []SecretInput{{Key: "A", Value: "s"}}}, "envKey", "duplicate"},
		{EnvInput{Clear: []EnvVar{{Key: "A", Value: "a\x00b"}}}, "envValue", "controlChars"},
		{EnvInput{Clear: []EnvVar{{Key: "A", Value: strings.Repeat("x", 70000)}}}, "envValue", "tooLong"},
		{EnvInput{Secrets: []SecretInput{{Key: "S", Value: ""}}}, "envValue", "required"},
		{EnvInput{Secrets: []SecretInput{{Key: "S", Keep: true}}}, "envValue", "required"},
		{EnvInput{Secrets: []SecretInput{{Key: "", Value: "x"}}}, "envKey", "required"},
	}
	for i, cs := range cases {
		_, err := c.SaveEnv(tid, cs.in)
		if err == nil {
			t.Fatalf("case %d accepted", i)
		}
		wantInvalid(t, err, cs.field, cs.reason)
	}
	// Nothing was written by the failed saves.
	if items, _ := c.Vault.List("target:" + tid); len(items) != 0 {
		t.Fatalf("vault written on failure: %d", len(items))
	}
	many := EnvInput{}
	for i := 0; i < 501; i++ {
		many.Clear = append(many.Clear, EnvVar{Key: "K" + strings.Repeat("A", i%5) + string(rune('A'+i%26)), Value: "v"})
	}
	_, err := c.SaveEnv(tid, many)
	wantInvalid(t, err, "env", "tooLong")
	if _, err := c.SaveEnv("missing", EnvInput{}); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("missing target: %v", err)
	}
	// Locked vault refuses.
	c.Vault.Lock()
	_ = c.Vault.Open()
	if _, err := c.SaveEnv(tid, EnvInput{Secrets: []SecretInput{{Key: "S", Value: "v"}}}); err != nil && !apperr.Is(err, apperr.VaultLocked) {
		t.Fatalf("locked: %v", err)
	}
}

func TestGitCredentialNegative(t *testing.T) {
	c := newCore(t)
	cases := []struct {
		in     GitTokenInput
		field  string
		reason string
	}{
		{GitTokenInput{Host: "", Token: "abcdefgh123"}, "host", "required"},
		{GitTokenInput{Host: "https://github.com", Token: "abcdefgh123"}, "host", "scheme"},
		{GitTokenInput{Host: "github.com:99999", Token: "abcdefgh123"}, "host", "range"},
		{GitTokenInput{Host: "github.com", Token: ""}, "token", "required"},
		{GitTokenInput{Host: "github.com", Token: "abc"}, "token", "tooShort"},
		{GitTokenInput{Host: "github.com", Token: "abc def ghi"}, "token", "whitespace"},
		{GitTokenInput{Host: "github.com", Token: "abcdefgh123", Username: "a b"}, "username", "format"},
		{GitTokenInput{Host: "github.com", Token: "abcdefgh123", Provider: "sourceforge"}, "provider", "format"},
		{GitTokenInput{Host: "github.com", Token: "abcdefgh123", CACert: "not pem"}, "caCert", "format"},
	}
	for _, cs := range cases {
		_, err := c.CreateGitToken(cs.in)
		wantInvalid(t, err, cs.field, cs.reason)
	}
	g, err := c.CreateGitToken(GitTokenInput{Name: "Kantor", Provider: "gitlab", Host: "Git.Kantor.co.id:8443", Token: "glpat-abcdefgh"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Host != "git.kantor.co.id:8443" {
		t.Fatalf("host %q", g.Host)
	}
	_, err = c.CreateGitToken(GitTokenInput{Name: "kantor", Host: "github.com", Token: "abcdefgh123"})
	wantInvalid(t, err, "name", "duplicate")

	// The token is never sent to another host.
	_, err = c.gitAuth(g.ID, "https://github.com/a/b")
	wantInvalid(t, err, "gitCredRef", "hostMismatch")
	_, err = c.gitAuth(g.ID, "https://git.kantor.co.id/a/b") // default port is not 8443
	wantInvalid(t, err, "gitCredRef", "hostMismatch")
	if a, err := c.gitAuth(g.ID, "https://git.kantor.co.id:8443/tim/app.git"); err != nil || a.Token != "glpat-abcdefgh" {
		t.Fatalf("matching host: %v", err)
	}
	_, err = c.GitBranches(context.Background(), "git@git.kantor.co.id:tim/app.git", g.ID)
	wantInvalid(t, err, "gitCredRef", "")

	// Deploy keys.
	_, err = c.CreateGitKey(GitKeyInput{Name: ""})
	wantInvalid(t, err, "name", "required")
	_, err = c.CreateGitKey(GitKeyInput{Name: "k", KeyPath: "/nope"})
	wantInvalid(t, err, "keyPath", "notFound")
	k, err := c.CreateGitKey(GitKeyInput{Name: "Repo key", Host: "git.kantor.co.id:2222"})
	if err != nil || !strings.HasPrefix(k.PublicKey, "ssh-ed25519 ") || k.Host != "git.kantor.co.id:2222" {
		t.Fatalf("deploy key: %+v %v", k, err)
	}

	// Host trust.
	if err := c.TrustGitHost("git.kantor.co.id:2222", "garbage"); err == nil {
		t.Fatal("bad key trusted")
	}
	if err := c.TrustGitHost("https://x", hostKey(t)); err == nil {
		t.Fatal("bad host trusted")
	}
	if err := c.TrustGitHost("git.kantor.co.id:2222", hostKey(t)); err != nil {
		t.Fatal(err)
	}
	keys, _ := c.DB.GitHostKeys()
	if keys["git.kantor.co.id:2222"] == "" {
		t.Fatalf("pin not stored: %v", keys)
	}
}

func TestRollbackAndOperateNegative(t *testing.T) {
	c := newCore(t)
	tid := newProject(t, c, "Site").Target.ID
	_, err := c.Rollback(tid, "abc; rm -rf /")
	wantInvalid(t, err, "version", "format")
	_, err = c.Rollback(tid, "-x")
	wantInvalid(t, err, "version", "format")
	if _, err := c.Rollback(tid, "abc1234"); err == nil {
		t.Fatal("rollback without server accepted")
	}
	if _, err := c.Operate(tid, "rm"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("bad kind: %v", err)
	}
	if _, err := c.Deploy(context.Background(), "missing", DeployOptions{}); err == nil {
		t.Fatal("missing target accepted")
	}
}

func TestStartIsAtomic(t *testing.T) {
	c := newCore(t)
	pv := newProject(t, c, "Site")
	j := &job{project: pv.Project, target: pv.Target, server: &store.Server{}}
	// Pretend a run holds the target, then race many starts.
	c.mu.Lock()
	c.byTgt[pv.Target.ID] = "held"
	c.mu.Unlock()
	var wg sync.WaitGroup
	var mu sync.Mutex
	started := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.start(j, KindDeploy, "", DeployOptions{}); err == nil {
				mu.Lock()
				started++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if started != 0 {
		t.Fatalf("%d runs started on a busy target", started)
	}
}

func TestReleaseKeepsOtherClaim(t *testing.T) {
	c := newCore(t)
	deploy := &store.Run{ID: "deploy", TargetID: "t1"}
	unlock := &store.Run{ID: "unlock", TargetID: "t1"}
	c.mu.Lock()
	c.active[deploy.ID] = &activeRun{run: deploy}
	c.active[unlock.ID] = &activeRun{run: unlock}
	c.byTgt["t1"] = deploy.ID
	// the lock release ends first: the deploy must still hold the target
	c.release(unlock)
	held := c.byTgt["t1"]
	c.release(deploy)
	_, still := c.byTgt["t1"]
	c.mu.Unlock()
	if held != deploy.ID {
		t.Fatalf("claim moved to %q", held)
	}
	if still {
		t.Fatal("claim not released after the deploy ended")
	}
}

func TestServiceTakenOnlyOnFirstDeploy(t *testing.T) {
	c := newCore(t)
	pv := newProject(t, c, "Shop")
	info := &sshx.ServerInfo{DockerVersion: "27.0.0", IsRoot: true}
	// Already deployed by Hantra, or the server can't be asked: no check.
	done := *pv.Target
	done.SetupDone = true
	if err := c.serviceTaken(nil, info, &done, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.serviceTaken(nil, &sshx.ServerInfo{}, pv.Target, ""); err != nil {
		t.Fatal(err)
	}
	if c.triedBefore(pv.Target.ID, "") {
		t.Fatal("fresh target counts as tried")
	}
	run := &store.Run{ID: "r1", TargetID: pv.Target.ID, Kind: KindSetup, Status: "failed", StartedAt: 1}
	if err := c.DB.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if c.triedBefore(pv.Target.ID, "r1") {
		t.Fatal("the current run must not count")
	}
	if !c.triedBefore(pv.Target.ID, "") {
		t.Fatal("an earlier setup must count")
	}
	// With an earlier attempt the server is not asked at all (nil client).
	if err := c.serviceTaken(nil, info, pv.Target, ""); err != nil {
		t.Fatal(err)
	}
}

func TestAppKeyCheck(t *testing.T) {
	tg := &store.Target{EnvClear: map[string]string{}, SecretKeys: []string{}}
	if appKeyCheck("node", tg) != nil {
		t.Fatal("node needs no app key")
	}
	if c := appKeyCheck("laravel", tg); c == nil || c.State != CheckWarn || c.Params["name"] != "APP_KEY" || c.Fix != "openEnv" {
		t.Fatalf("laravel without APP_KEY: %+v", c)
	}
	tg.SecretKeys = []string{"SECRET_KEY_BASE"}
	if c := appKeyCheck("rails", tg); c == nil || c.State != CheckOK || c.Params["name"] != "SECRET_KEY_BASE" {
		t.Fatalf("rails with SECRET_KEY_BASE: %+v", c)
	}
	if c := appKeyCheck("phoenix", tg); c.State != CheckOK {
		t.Fatalf("phoenix: %+v", c)
	}
	tg.SecretKeys = nil
	tg.EnvClear["APP_KEY"] = "base64:x"
	if c := appKeyCheck("laravel", tg); c.State != CheckOK {
		t.Fatalf("laravel with APP_KEY in env: %+v", c)
	}
}

func TestFreeRegistryPort(t *testing.T) {
	if p := freeRegistryPort(func(int) bool { return true }); p != 5555 {
		t.Fatalf("default: %d", p)
	}
	busy := map[int]bool{5555: true, 5556: true}
	if p := freeRegistryPort(func(p int) bool { return !busy[p] }); p != 5557 {
		t.Fatalf("next free: %d", p)
	}
	seen := []int{}
	freeRegistryPort(func(p int) bool { seen = append(seen, p); return false })
	for _, p := range seen {
		if p == 5000 || p == 7000 {
			t.Fatalf("tried AirPlay's port %d", p)
		}
	}
	if p := freeRegistryPort(func(int) bool { return false }); p != 0 {
		t.Fatalf("none free: %d", p)
	}
	// A port something listens on is not free.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if portFree(l.Addr().(*net.TCPAddr).Port) {
		t.Fatal("listening port reported free")
	}
}
