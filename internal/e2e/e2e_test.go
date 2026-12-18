//go:build e2e

// End-to-end tests against a throwaway "VPS": a privileged container with
// OpenSSH and Docker (see vps/Dockerfile). They drive Hantra through the
// same services the UI calls, run real Kamal deploys and check the result
// over HTTP.
//
//	docker build -t hantra-e2e-vps:1 internal/e2e/vps
//	HANTRA_E2E_HOST=<this machine's LAN IP> go test -tags e2e -v -timeout 60m ./internal/e2e
//
// The host must be an address both this machine and Docker's host network
// can reach, so Hantra (here) and Kamal (in Docker) see the same server.
package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"hantra/internal/app"
	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/portal"
	"hantra/internal/store"
	"hantra/internal/vault"
)

const (
	vpsImage     = "hantra-e2e-vps:1"
	rootPassword = "e2e-root-password"
	secretValue  = "s3cr3t-e2e-value-91f2"
	vaultPass    = "a long e2e vault passphrase"
)

type vps struct {
	name     string
	sshPort  int
	httpPort int
}

func (v vps) exec(t *testing.T, cmd string) string {
	t.Helper()
	out, err := exec.Command("docker", "exec", v.name, "sh", "-c", cmd).CombinedOutput()
	if err != nil {
		t.Fatalf("on %s: %s: %v\n%s", v.name, cmd, err, out)
	}
	return string(out)
}

func startVPS(t *testing.T, name string, sshPort, httpPort int) vps {
	t.Helper()
	_ = exec.Command("docker", "rm", "-f", name).Run()
	out, err := exec.Command("docker", "run", "-d", "--privileged", "--name", name,
		"-p", fmt.Sprintf("%d:22", sshPort), "-p", fmt.Sprintf("%d:80", httpPort), vpsImage).CombinedOutput()
	if err != nil {
		t.Fatalf("start %s: %v\n%s", name, err, out)
	}
	if os.Getenv("HANTRA_E2E_KEEP") == "" {
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	}
	v := vps{name, sshPort, httpPort}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if exec.Command("docker", "exec", name, "docker", "info").Run() == nil {
			return v
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("%s: docker did not start", name)
	return v
}

type harness struct {
	t    *testing.T
	b    *app.Bundle
	c    *core.Core
	dir  string
	host string
	ctx  context.Context

	log *eventLog
}

type eventLog struct {
	mu     sync.Mutex
	events []string
	appLog []string
	// appLogEnded is the error code the last log stream ended with.
	appLogEnded string
}

// with returns the harness reporting to a subtest's t.
func (h *harness) with(t *testing.T) *harness {
	cp := *h
	cp.t = t
	return &cp
}

func newHarness(t *testing.T, host string) *harness {
	h := &harness{t: t, dir: t.TempDir(), host: host, ctx: context.Background(), log: &eventLog{}}
	if err := os.MkdirAll(filepath.Join(h.dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	c, err := core.New(filepath.Join(h.dir, "data"), vault.NewMemKeyring(), events.Func(func(name string, data any) {
		h.log.mu.Lock()
		defer h.log.mu.Unlock()
		h.log.events = append(h.log.events, name)
		if ev, ok := data.(core.AppLogEvent); ok {
			h.log.appLog = append(h.log.appLog, ev.Lines...)
		}
		if name == events.AppLogEnded {
			if m, ok := data.(map[string]string); ok {
				h.log.appLogEnded = m["errorCode"]
			}
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	h.c = c
	h.b = app.New(c, nil)
	return h
}

func code(err error) apperr.Code {
	if err == nil {
		return ""
	}
	return apperr.From(err).Code
}

// wait blocks until the run ends and returns it.
func (h *harness) wait(runID string) *store.Run {
	h.t.Helper()
	deadline := time.Now().Add(15 * time.Minute)
	for time.Now().Before(deadline) {
		r, err := h.b.Deploys.Run(runID)
		if err != nil {
			h.t.Fatal(err)
		}
		if r.Status != "running" {
			return r
		}
		time.Sleep(time.Second)
	}
	h.t.Fatalf("run %s did not finish", runID)
	return nil
}

func (h *harness) mustSucceed(runID string) *store.Run {
	h.t.Helper()
	r := h.wait(runID)
	if r.Status != "success" {
		lines, lerr := h.b.Deploys.RunLog(runID)
		h.saveLog(runID, lines)
		h.t.Fatalf("run %s (%s) ended %s with %s %v (log err %v, %d lines)\n%s", runID, r.Kind, r.Status, r.ErrorCode, r.ErrorParams, lerr, len(lines), tail(lines, 60))
	}
	return r
}

// saveLog keeps a run's full log when HANTRA_E2E_LOGDIR is set.
func (h *harness) saveLog(runID string, lines []string) {
	if d := os.Getenv("HANTRA_E2E_LOGDIR"); d != "" {
		_ = os.WriteFile(filepath.Join(d, runID+".log"), []byte(strings.Join(lines, "\n")), 0o644)
	}
}

func (h *harness) mustFail(runID string, want apperr.Code) *store.Run {
	h.t.Helper()
	r := h.wait(runID)
	if r.Status == "success" || apperr.Code(r.ErrorCode) != want {
		lines, _ := h.b.Deploys.RunLog(runID)
		h.t.Fatalf("run %s: want failure %s, got %s %s\n%s", runID, want, r.Status, r.ErrorCode, tail(lines, 40))
	}
	return r
}

func tail(lines []string, n int) string {
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// get fetches url with an optional Host header, retrying briefly while the
// proxy switches over.
func get(t *testing.T, url, host string) (int, string) {
	t.Helper()
	var last error
	for i := 0; i < 20; i++ {
		req, _ := http.NewRequest("GET", url, nil)
		if host != "" {
			req.Host = host
		}
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			return res.StatusCode, string(b)
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("GET %s: %v", url, last)
	return 0, ""
}

func (h *harness) addServer(v vps, user, password string) *store.Server {
	t := h.t
	t.Helper()
	hk, err := h.b.Servers.ScanHostKey(h.ctx, h.host, v.sshPort)
	if err != nil {
		t.Fatalf("scan host key: %v", err)
	}
	srv, err := h.b.Servers.Create(h.ctx, core.ServerInput{Name: v.name, Host: h.host, Port: v.sshPort, User: user, AuthMethod: "generate", HostKey: hk.Key})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	if _, err := h.b.Servers.InstallKey(h.ctx, srv.ID, "wrong password"); code(err) != apperr.SSHPasswordRejected {
		t.Fatalf("wrong password: got %v", err)
	}
	if srv, err = h.b.Servers.InstallKey(h.ctx, srv.ID, password); err != nil {
		t.Fatalf("install key: %v", err)
	}
	if srv, err = h.b.Servers.Test(h.ctx, srv.ID); err != nil {
		t.Fatalf("test server: %v", err)
	}
	if !srv.KeyInstalled {
		t.Fatal("key not installed")
	}
	return srv
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func nodeApp(version string) map[string]string {
	return map[string]string{
		"package.json": `{"name":"e2e-node","version":"1.0.0","private":true,"scripts":{"start":"node server.js"}}`,
		"server.js": `const http = require('http'), crypto = require('crypto')
http.createServer((q, s) => {
  const k = process.env.API_KEY || ''
  console.log('hit ' + q.url + ' key=' + k) // the stream must mask k
  s.setHeader('content-type', 'application/json')
  s.end(JSON.stringify({ v: '` + version + `', greeting: process.env.GREETING || '', keyHash: crypto.createHash('sha256').update(k).digest('hex') }))
}).listen(process.env.PORT || 3000)
`,
	}
}

type nodeReply struct {
	V        string `json:"v"`
	Greeting string `json:"greeting"`
	KeyHash  string `json:"keyHash"`
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func readiness(h *harness, targetID string) map[string]*core.ReadyCheck {
	h.t.Helper()
	r, err := h.b.Deploys.Readiness(h.ctx, targetID)
	if err != nil {
		h.t.Fatal(err)
	}
	out := map[string]*core.ReadyCheck{}
	for _, c := range r.Checks {
		out[c.Key] = c
	}
	return out
}

// noSecretOnDisk walks dir and fails if the secret value appears anywhere.
func noSecretOnDisk(t *testing.T, dir, secret string) {
	t.Helper()
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || fi.Size() > 64<<20 {
			return nil
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), secret) {
			t.Errorf("secret value found in %s", p)
		}
		return nil
	})
}

func TestEndToEnd(t *testing.T) {
	host := os.Getenv("HANTRA_E2E_HOST")
	if host == "" {
		t.Skip("set HANTRA_E2E_HOST to run end-to-end tests")
	}
	h := newHarness(t, host)
	v1 := startVPS(t, "hantra-e2e-vps1", 2222, 8080)

	if err := h.b.Vault.Setup("passphrase", vaultPass); err != nil {
		t.Fatal(err)
	}
	srv := h.addServer(v1, "root", rootPassword)
	base := fmt.Sprintf("http://%s:%d/", host, v1.httpPort)

	// ---- Node app from a folder ----
	nodeDir := filepath.Join(h.dir, "node-app")
	writeFiles(t, nodeDir, nodeApp("one"))
	ins, err := h.b.Projects.InspectFolder(h.ctx, nodeDir)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Detect.Framework != "node" {
		t.Fatalf("detected %q", ins.Detect.Framework)
	}
	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: "Node App", SourceType: "local", LocalPath: nodeDir, Framework: ins.Detect.Framework,
		PackageManager: ins.Detect.PackageManager, AppPort: 3000, HealthcheckPath: "/", DockerfileMode: "generated", ServerID: srv.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	tid := pv.Target.ID
	if _, err := h.b.Projects.SaveEnv(tid, core.EnvInput{
		Clear:   []core.EnvVar{{Key: "GREETING", Value: "hello"}},
		Secrets: []core.SecretInput{{Key: "API_KEY", Value: secretValue}},
	}); err != nil {
		t.Fatal(err)
	}

	checks := readiness(h, tid)
	for _, k := range []string{"laptopDocker", "vault", "source", "server", "serverDocker", "service", "ports", "disk"} {
		if c := checks[k]; c == nil || c.State != core.CheckOK {
			t.Fatalf("readiness %s: %+v", k, c)
		}
	}

	runID, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	first := h.mustSucceed(runID)
	if first.Kind != "setup" {
		t.Fatalf("first run kind %s", first.Kind)
	}
	var rep nodeReply
	if st, body := get(t, base, ""); st != 200 || json.Unmarshal([]byte(body), &rep) != nil || rep.V != "one" || rep.Greeting != "hello" || rep.KeyHash != sha(secretValue) {
		t.Fatalf("after first deploy: %d %s", st, body)
	}
	logLines, _ := h.b.Deploys.RunLog(runID)
	if strings.Contains(strings.Join(logLines, "\n"), secretValue) {
		t.Fatal("secret value in the run log")
	}
	noSecretOnDisk(t, h.dir, secretValue)

	t.Log("node app: first deploy ok")

	t.Run("node redeploy, env, rollback and operations", func(t *testing.T) { nodeLifecycle(t, h.with(t), tid, nodeDir, base) })
	t.Run("a deploy can be cancelled and the target is free again", func(t *testing.T) { cancelRun(t, h.with(t), tid) })
	t.Run("static site with a domain next to the node app", func(t *testing.T) { staticSite(t, h.with(t), srv, base) })
	t.Run("ready-made image, tag change", func(t *testing.T) { imageProject(t, h.with(t), srv, v1, base) })
	t.Run("git over SSH with a deploy key", func(t *testing.T) { gitProject(t, h.with(t), srv, v1, base) })
	t.Run("failed builds and health checks leave running apps alone", func(t *testing.T) { failures(t, h.with(t), srv, base) })
	t.Run("another app with the same service name", func(t *testing.T) { foreignService(t, h.with(t), srv, v1, base) })
	t.Run("second server: busy port, changed host key, key removal", func(t *testing.T) { secondServer(t, h.with(t)) })
	t.Run("web portal over HTTP", func(t *testing.T) { portalFlow(t, h.with(t)) })
	t.Run("remove apps and clean up", func(t *testing.T) { removeAll(t, h.with(t), srv, v1, base) })

	noSecretOnDisk(t, h.dir, secretValue)
	left, _ := filepath.Glob(filepath.Join(h.dir, "data", "workspaces", "kamal-*"))
	if len(left) != 0 {
		t.Errorf("temporary Kamal folders left behind: %v", left)
	}
}

func nodeReplyOf(t *testing.T, url, host string) nodeReply {
	t.Helper()
	var rep nodeReply
	st, body := get(t, url, host)
	if st != 200 || json.Unmarshal([]byte(body), &rep) != nil {
		t.Fatalf("GET %s: %d %s", url, st, body)
	}
	return rep
}

func nodeLifecycle(t *testing.T, h *harness, tid, dir, base string) {
	if _, err := h.b.Projects.PreviewConfig(tid); err != nil {
		t.Fatal(err)
	}
	// New code, a changed variable and a new secret value.
	writeFiles(t, dir, nodeApp("two"))
	if _, err := h.b.Projects.SaveEnv(tid, core.EnvInput{
		Clear:   []core.EnvVar{{Key: "GREETING", Value: "hi again"}},
		Secrets: []core.SecretInput{{Key: "API_KEY", Value: secretValue + "-2"}},
	}); err != nil {
		t.Fatal(err)
	}
	run, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.mustSucceed(run); r.Kind != "deploy" {
		t.Fatalf("second run kind %s", r.Kind)
	}
	if rep := nodeReplyOf(t, base, ""); rep.V != "two" || rep.Greeting != "hi again" || rep.KeyHash != sha(secretValue+"-2") {
		t.Fatalf("after redeploy: %+v", rep)
	}
	// Keeping a secret must not change it.
	if _, err := h.b.Projects.SaveEnv(tid, core.EnvInput{
		Clear:   []core.EnvVar{{Key: "GREETING", Value: "hi again"}},
		Secrets: []core.SecretInput{{Key: "API_KEY", Keep: true}},
	}); err != nil {
		t.Fatal(err)
	}

	versions, err := h.b.Deploys.Versions(tid)
	if err != nil || len(versions) < 2 {
		t.Fatalf("versions: %v %d", err, len(versions))
	}
	old := versions[len(versions)-1].Version
	if _, err := h.b.Deploys.Rollback(tid, "not-a-version"); err == nil {
		t.Fatal("rollback to an unknown version accepted")
	}
	run, err = h.b.Deploys.Rollback(tid, old)
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)
	if rep := nodeReplyOf(t, base, ""); rep.V != "one" {
		t.Fatalf("after rollback: %+v", rep)
	}
	p, _ := h.b.Projects.Get(mustProjectOf(t, h, tid))
	if p.Target.CurrentVersion != old {
		t.Fatalf("current version %s, want %s", p.Target.CurrentVersion, old)
	}

	for _, kind := range []string{"restart", "prune", "lock_release"} {
		run, err := h.b.Deploys.Operate(tid, kind)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		h.mustSucceed(run)
	}
	if rep := nodeReplyOf(t, base, ""); rep.V != "one" {
		t.Fatalf("after operations: %+v", rep)
	}

	// Two deploys at once: the second is refused.
	run, err = h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{}); code(err) != apperr.Busy {
		t.Fatalf("second deploy at once: %v", err)
	}
	if a := h.b.Deploys.Active(tid); a == nil || a.Run.ID != run {
		t.Fatalf("active run: %+v", a)
	}
	h.mustSucceed(run)
	if rep := nodeReplyOf(t, base, ""); rep.V != "two" {
		t.Fatalf("after deploying again: %+v", rep)
	}

	// App logs stream and stop.
	if err := h.b.Deploys.StartAppLogs(tid, 20); err != nil {
		t.Fatal(err)
	}
	get(t, base, "")
	deadline := time.Now().Add(60 * time.Second)
	for {
		h.log.mu.Lock()
		got := strings.Contains(strings.Join(h.log.appLog, "\n"), "hit /")
		ended := h.log.appLogEnded != ""
		h.log.mu.Unlock()
		if got || ended {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no app log lines")
		}
		time.Sleep(500 * time.Millisecond)
	}
	h.b.Deploys.StopAppLogs(tid)
	h.log.mu.Lock()
	joined := strings.Join(h.log.appLog, "\n")
	h.log.mu.Unlock()
	if strings.Contains(joined, secretValue) {
		t.Fatal("secret value in app logs")
	}
	if !strings.Contains(joined, "hit /") || !strings.Contains(joined, "key=") {
		t.Fatalf("app log stream did not carry the app's output:\n%s", joined)
	}
	h.log.mu.Lock()
	ended := h.log.appLogEnded
	h.log.mu.Unlock()
	if ended != "" {
		t.Fatalf("app log stream ended with %s", ended)
	}
}

func mustProjectOf(t *testing.T, h *harness, tid string) string {
	t.Helper()
	list, err := h.b.Projects.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Target != nil && p.Target.ID == tid {
			return p.ID
		}
	}
	t.Fatalf("no project for target %s", tid)
	return ""
}

func cancelRun(t *testing.T, h *harness, tid string) {
	run, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if err := h.b.Deploys.Cancel(run); err != nil {
		t.Fatal(err)
	}
	r := h.wait(run)
	if r.Status == "success" {
		t.Log("run finished before the cancel landed")
	} else if r.ErrorCode != string(apperr.DeployCancelled) {
		t.Fatalf("cancelled run: %s %s", r.Status, r.ErrorCode)
	}
	// The target must be free, and a stale Kamal lock must not block.
	run, err = h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r = h.wait(run)
	if r.Status != "success" {
		if r.ErrorCode != string(apperr.DeployLocked) {
			h.mustSucceed(run)
		}
		rel, err := h.b.Deploys.Operate(tid, "lock_release")
		if err != nil {
			t.Fatal(err)
		}
		h.mustSucceed(rel)
		run, err = h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
		if err != nil {
			t.Fatal(err)
		}
		h.mustSucceed(run)
	}
}

func createFolderProject(t *testing.T, h *harness, srv *store.Server, name, dir, domain string, port int, mode string) *core.ProjectView {
	t.Helper()
	ins, err := h.b.Projects.InspectFolder(h.ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	fw := ins.Detect.Framework
	if mode == "existing" {
		fw = ""
	}
	if port == 0 {
		port = ins.Detect.AppPort
	}
	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: name, SourceType: "local", LocalPath: dir, Framework: fw, PackageManager: ins.Detect.PackageManager,
		AppPort: port, HealthcheckPath: "/", DockerfileMode: mode, ServerID: srv.ID, Domain: domain,
	})
	if err != nil {
		t.Fatalf("create %s: %v %v", name, err, apperr.From(err).Params)
	}
	return plainHTTP(t, h, pv)
}

// plainHTTP turns HTTPS off: the e2e domains are fake, so there is no DNS
// and no certificate to get.
func plainHTTP(t *testing.T, h *harness, pv *core.ProjectView) *core.ProjectView {
	t.Helper()
	if pv.Target.Domain == "" {
		return pv
	}
	up := core.ProjectUpdate{
		Name: pv.Name, Framework: pv.Framework, PackageManager: pv.PackageManager, AppPort: pv.AppPort,
		HealthcheckPath: pv.HealthcheckPath, DockerfileMode: pv.DockerfileMode, GitBranch: pv.GitBranch, GitCredRef: pv.GitCredRef,
		LocalPath: pv.LocalPath, Image: pv.Image, ServerID: pv.Target.ServerID, ServiceName: pv.Target.ServiceName,
		Domain: pv.Target.Domain, SSL: false,
	}
	out, err := h.b.Projects.Update(pv.ID, up)
	if err != nil {
		t.Fatalf("turn off HTTPS for %s: %v %v", pv.Name, err, apperr.From(err).Params)
	}
	return out
}

func deployOK(t *testing.T, h *harness, tid string) {
	t.Helper()
	run, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)
}

func staticSite(t *testing.T, h *harness, srv *store.Server, base string) {
	dir := filepath.Join(h.dir, "static-site")
	writeFiles(t, dir, map[string]string{"index.html": "<!doctype html><title>e2e</title><p>static e2e page</p>"})
	pv := createFolderProject(t, h, srv, "Static Site", dir, "static.e2e.test", 0, "generated")
	if pv.Framework != "static" {
		t.Fatalf("framework %s", pv.Framework)
	}
	deployOK(t, h, pv.Target.ID)
	if st, body := get(t, base, "static.e2e.test"); st != 200 || !strings.Contains(body, "static e2e page") {
		t.Fatalf("static site: %d %s", st, body)
	}
	if rep := nodeReplyOf(t, base, ""); rep.V == "" {
		t.Fatal("node app gone after adding a second app")
	}
}

func imageProject(t *testing.T, h *harness, srv *store.Server, v vps, base string) {
	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: "Whoami", SourceType: "image", Image: "traefik/whoami:v1.11.0", AppPort: 80, HealthcheckPath: "/", ServerID: srv.ID, Domain: "whoami.e2e.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	pv = plainHTTP(t, h, pv)
	deployOK(t, h, pv.Target.ID)
	if st, body := get(t, base, "whoami.e2e.test"); st != 200 || !strings.Contains(body, "Hostname") {
		t.Fatalf("whoami: %d %s", st, body)
	}
	up := core.ProjectUpdate{Name: pv.Name, Image: "traefik/whoami:v1.10.4", AppPort: 80, HealthcheckPath: "/", ServerID: srv.ID, Domain: "whoami.e2e.test", ServiceName: pv.Target.ServiceName, SSL: false}
	if _, err := h.b.Projects.Update(pv.ID, up); err != nil {
		t.Fatal(err)
	}
	deployOK(t, h, pv.Target.ID)
	if st, body := get(t, base, "whoami.e2e.test"); st != 200 || !strings.Contains(body, "Hostname") {
		t.Fatalf("whoami after tag change: %d %s", st, body)
	}
	// A rollback says which image goes live again.
	vs, err := h.b.Deploys.Versions(pv.Target.ID)
	if err != nil || len(vs) < 2 {
		t.Fatalf("versions: %v %d", err, len(vs))
	}
	first := vs[len(vs)-1]
	run, err := h.b.Deploys.Rollback(pv.Target.ID, first.Version)
	if err != nil {
		t.Fatal(err)
	}
	if r := h.mustSucceed(run); r.CommitInfo != "traefik/whoami:v1.11.0" {
		t.Fatalf("rollback run says %q", r.CommitInfo)
	}
	if st, _ := get(t, base, "whoami.e2e.test"); st != 200 {
		t.Fatalf("whoami after rollback: %d", st)
	}
	// A version whose container was cleaned up can't be rolled back to.
	newer := vs[0].Version
	v.exec(t, "docker rm -f "+pv.Target.ServiceName+"-web-"+newer+" >/dev/null")
	if _, err := h.b.Deploys.Rollback(pv.Target.ID, newer); code(err) != apperr.VersionGone {
		t.Fatalf("rollback to a removed version: %v", err)
	}
}

func gitProject(t *testing.T, h *harness, srv *store.Server, v vps, base string) {
	// A bare repository on the VPS, reached over its SSH port.
	v.exec(t, `set -e
mkdir -p /home/git/.ssh && chmod 700 /home/git/.ssh
rm -rf /home/git/site.git /tmp/site && git init -q --bare -b main /home/git/site.git
git init -q -b main /tmp/site && cd /tmp/site
printf '<!doctype html><p>from git e2e</p>' > index.html
git -c user.email=e2e@example.com -c user.name=e2e add . && git -c user.email=e2e@example.com -c user.name=e2e commit -qm first
git push -q /home/git/site.git main
chown -R git:git /home/git`)
	cred, err := h.b.Projects.CreateGitKey(core.GitKeyInput{Name: "e2e deploy key", Provider: "other", Host: h.host})
	if err != nil {
		t.Fatalf("create git key: %v", err)
	}
	if !strings.HasPrefix(cred.PublicKey, "ssh-") {
		t.Fatalf("public key %q", cred.PublicKey)
	}
	v.exec(t, fmt.Sprintf("echo '%s' >> /home/git/.ssh/authorized_keys && chown -R git:git /home/git/.ssh && chmod 600 /home/git/.ssh/authorized_keys", strings.TrimSpace(cred.PublicKey)))
	url := fmt.Sprintf("ssh://git@%s:%d/home/git/site.git", h.host, v.sshPort)
	if _, err := h.b.Projects.InspectGit(h.ctx, url, "main", cred.ID); err == nil {
		t.Fatal("unknown git host accepted without pinning its key")
	}
	hk, err := h.b.Projects.ScanGitHost(h.ctx, url)
	if err != nil {
		t.Fatalf("scan git host: %v", err)
	}
	if err := h.b.Projects.TrustGitHost(hostPort(h.host, v.sshPort), hk.Key); err != nil {
		if err2 := h.b.Projects.TrustGitHost(h.host, hk.Key); err2 != nil {
			t.Fatalf("trust git host: %v / %v", err, err2)
		}
	}
	ins, err := h.b.Projects.InspectGit(h.ctx, url, "main", cred.ID)
	if err != nil {
		t.Fatalf("inspect git: %v", err)
	}
	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: "Git Site", SourceType: "git", PendingID: ins.PendingID, GitURL: url, GitBranch: "main", GitCredRef: cred.ID,
		Framework: ins.Detect.Framework, AppPort: ins.Detect.AppPort, HealthcheckPath: "/", DockerfileMode: "generated",
		ServerID: srv.ID, Domain: "git.e2e.test",
	})
	if err != nil {
		t.Fatalf("create git project: %v", err)
	}
	pv = plainHTTP(t, h, pv)
	checks := readiness(h, pv.Target.ID)
	if c := checks["source"]; c.State != core.CheckOK {
		t.Fatalf("git source check: %+v", c)
	}
	deployOK(t, h, pv.Target.ID)
	if st, body := get(t, base, "git.e2e.test"); st != 200 || !strings.Contains(body, "from git e2e") {
		t.Fatalf("git site: %d %s", st, body)
	}
	// A new commit is picked up by the next deploy.
	v.exec(t, `set -e; git config --global --add safe.directory '*'; cd /tmp/site; printf '<!doctype html><p>second commit</p>' > index.html
git -c user.email=e2e@example.com -c user.name=e2e commit -qam second && git push -q /home/git/site.git main && chown -R git:git /home/git`)
	deployOK(t, h, pv.Target.ID)
	if st, body := get(t, base, "git.e2e.test"); st != 200 || !strings.Contains(body, "second commit") {
		t.Fatalf("git site after a new commit: %d %s", st, body)
	}
}

func hostPort(host string, port int) string {
	if port == 22 {
		return host
	}
	return fmt.Sprintf("[%s]:%d", host, port)
}

func failures(t *testing.T, h *harness, srv *store.Server, base string) {
	// A Dockerfile that fails to build.
	dir := filepath.Join(h.dir, "broken-build")
	writeFiles(t, dir, map[string]string{"Dockerfile": "FROM alpine:3.25.1\nRUN echo building && exit 3\n", "index.html": "x"})
	pv := createFolderProject(t, h, srv, "Broken Build", dir, "broken.e2e.test", 8080, "existing")
	run, err := h.b.Deploys.Deploy(h.ctx, pv.Target.ID, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h.mustFail(run, apperr.BuildFailed)

	// An app that never answers on the configured port.
	dir = filepath.Join(h.dir, "wrong-port")
	writeFiles(t, dir, map[string]string{
		"package.json": `{"name":"wrong-port","private":true,"scripts":{"start":"node server.js"}}`,
		"server.js":    "require('http').createServer((q, s) => s.end('x')).listen(3000) // ignores PORT\n",
	})
	pv = createFolderProject(t, h, srv, "Wrong Port", dir, "wrongport.e2e.test", 4999, "generated")
	run, err = h.b.Deploys.Deploy(h.ctx, pv.Target.ID, core.DeployOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r := h.mustFail(run, apperr.HealthcheckFailed)
	if r.ErrorParams["port"] != "4999" {
		t.Fatalf("health check params %v", r.ErrorParams)
	}
	// Everything that ran before still runs.
	if rep := nodeReplyOf(t, base, ""); rep.V != "two" {
		t.Fatalf("node app after failures: %+v", rep)
	}
	if st, _ := get(t, base, "static.e2e.test"); st != 200 {
		t.Fatalf("static site after failures: %d", st)
	}
}

func foreignService(t *testing.T, h *harness, srv *store.Server, v vps, base string) {
	v.exec(t, "docker rm -f not-hantra >/dev/null 2>&1; docker run -d --name not-hantra --label service=foreign-app alpine:3.20 sleep 86400 >/dev/null 2>&1 || (docker pull -q alpine:3.20 >/dev/null && docker run -d --name not-hantra --label service=foreign-app alpine:3.20 sleep 86400)")
	dir := filepath.Join(h.dir, "foreign-app")
	writeFiles(t, dir, map[string]string{"index.html": "<p>hantra took over</p>"})
	pv := createFolderProject(t, h, srv, "Foreign App", dir, "foreign.e2e.test", 0, "generated")
	if pv.Target.ServiceName != "foreign-app" {
		t.Fatalf("service %s", pv.Target.ServiceName)
	}
	if c := readiness(h, pv.Target.ID)["service"]; c.State != core.CheckWarn || c.Code != string(apperr.ServiceTaken) {
		t.Fatalf("service check: %+v", c)
	}
	if _, err := h.b.Deploys.Deploy(h.ctx, pv.Target.ID, core.DeployOptions{}); code(err) != apperr.ServiceTaken {
		t.Fatalf("deploy over a foreign app: %v", err)
	}
	run, err := h.b.Deploys.Deploy(h.ctx, pv.Target.ID, core.DeployOptions{TakeOver: true})
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)
	if st, body := get(t, base, "foreign.e2e.test"); st != 200 || !strings.Contains(body, "hantra took over") {
		t.Fatalf("taken over app: %d %s", st, body)
	}
}

func secondServer(t *testing.T, h *harness) {
	v2 := startVPS(t, "hantra-e2e-vps2", 2232, 18181)
	// An existing key without a final newline, and a web server on port 80.
	other := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEXISTINGKEYEXISTINGKEYEXISTINGKEYEXISTINGK owner@laptop"
	v2.exec(t, fmt.Sprintf("mkdir -p /root/.ssh && printf '%%s' '%s' > /root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys", other))
	v2.exec(t, "docker run -d --name old-nginx -p 80:80 nginx:1.27-alpine >/dev/null")
	srv := h.addServer(v2, "root", rootPassword)
	keys := v2.exec(t, "cat /root/.ssh/authorized_keys")
	lines := strings.Split(strings.TrimSpace(keys), "\n")
	if len(lines) != 2 || lines[0] != other || !strings.HasPrefix(lines[1], "ssh-") {
		t.Fatalf("authorized_keys after install:\n%s", keys)
	}

	dir := filepath.Join(h.dir, "on-second")
	writeFiles(t, dir, map[string]string{"index.html": "x"})
	pv := createFolderProject(t, h, srv, "Second Server App", dir, "", 0, "generated")
	if c := readiness(h, pv.Target.ID)["ports"]; c.State != core.CheckFail || c.Code != string(apperr.PortInUse) || c.Note != "container" || c.Params["name"] != "old-nginx" {
		t.Fatalf("ports check with nginx on 80: %+v", c)
	}

	// The server's identity changes: everything stops.
	v2.exec(t, "rm -f /etc/ssh/ssh_host_* && ssh-keygen -A >/dev/null && kill -HUP $(cat /var/run/sshd.pid)")
	time.Sleep(time.Second)
	if _, err := h.b.Servers.Test(h.ctx, srv.ID); code(err) != apperr.HostKeyChanged {
		t.Fatalf("changed host key: %v", err)
	}
	if c := readiness(h, pv.Target.ID)["server"]; c.State != core.CheckFail || c.Code != string(apperr.HostKeyChanged) {
		t.Fatalf("server check with a changed key: %+v", c)
	}
	hk, err := h.b.Servers.ScanHostKey(h.ctx, h.host, v2.sshPort)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.b.Servers.TrustHostKey(srv.ID, hk.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := h.b.Servers.Test(h.ctx, srv.ID); err != nil {
		t.Fatalf("after trusting the new key: %v", err)
	}

	// Removing the server takes away only Hantra's key line.
	if err := h.b.Projects.Delete(pv.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.b.Servers.Delete(h.ctx, srv.ID, true); err != nil {
		t.Fatal(err)
	}
	if keys := strings.TrimSpace(v2.exec(t, "cat /root/.ssh/authorized_keys")); keys != other {
		t.Fatalf("authorized_keys after removal:\n%s", keys)
	}
	if out := v2.exec(t, "docker ps --format '{{.Names}}'"); !strings.Contains(out, "old-nginx") {
		t.Fatal("the existing web server was touched")
	}
}

func removeAll(t *testing.T, h *harness, srv *store.Server, v vps, base string) {
	list, err := h.b.Projects.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Target == nil || !p.Target.SetupDone {
			if err := h.b.Projects.Delete(p.ID); err != nil {
				t.Fatal(err)
			}
			continue
		}
		// Logs of a stopped app end with a clear reason instead of hanging.
		v.exec(t, "docker ps -q --filter label=service="+p.Target.ServiceName+" | xargs -r docker stop -t 1 >/dev/null")
		h.log.mu.Lock()
		h.log.appLogEnded = ""
		h.log.mu.Unlock()
		if err := h.b.Deploys.StartAppLogs(p.Target.ID, 5); err != nil {
			t.Fatal(err)
		}
		for i := 0; ; i++ {
			h.log.mu.Lock()
			ended := h.log.appLogEnded
			h.log.mu.Unlock()
			if ended == string(apperr.AppNotRunning) {
				break
			}
			if ended != "" || i > 120 {
				t.Fatalf("logs of stopped %s ended with %q", p.Name, ended)
			}
			time.Sleep(250 * time.Millisecond)
		}
		run, err := h.b.Deploys.Operate(p.Target.ID, "remove")
		if err != nil {
			t.Fatalf("remove %s: %v", p.Name, err)
		}
		h.mustSucceed(run)
		if err := h.b.Deploys.StartAppLogs(p.Target.ID, 5); code(err) != apperr.ServerNotReady {
			t.Fatalf("logs after remove: %v", err)
		}
		if err := h.b.Projects.Delete(p.ID); err != nil {
			t.Fatal(err)
		}
		svc := p.Target.ServiceName
		if out := v.exec(t, "docker ps --format '{{.Names}}'"); !strings.Contains(out, "kamal-proxy") {
			t.Fatalf("kamal-proxy gone after removing %s", p.Name)
		}
		if out := v.exec(t, "ls /root/.kamal/apps 2>/dev/null; true"); strings.Contains(out, svc) {
			t.Errorf("env files of %s left on the server: %s", svc, v.exec(t, "find /root/.kamal/apps/"+svc+" -type f; true"))
		}
		// Apps that are still deployed keep answering.
		if p.Name != "Static Site" {
			if still, _ := h.b.Projects.List(); hasProject(still, "Static Site") {
				if st, _ := get(t, base, "static.e2e.test"); st != 200 {
					t.Fatalf("static site down after removing %s: %d", p.Name, st)
				}
			}
		}
	}
	out := v.exec(t, "docker ps -a --format '{{.Names}} {{.Label \"service\"}}'")
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(line, "node-app") || strings.Contains(line, "static-site") || strings.Contains(line, "whoami") || strings.Contains(line, "git-site") {
			t.Errorf("left on the server after remove: %s", line)
		}
	}
	if !strings.Contains(out, "not-hantra") {
		t.Log("note: the foreign container was removed by the takeover (expected when the user confirms)")
	}
}

type portalClient struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *portalClient) post(path string, body any) (int, []byte) {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", c.base+path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hantra", "1")
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

// call runs a service method; on success it decodes into out.
func (c *portalClient) call(out any, method string, args ...any) apperr.Code {
	c.t.Helper()
	if args == nil {
		args = []any{}
	}
	st, body := c.post("/api/call", map[string]any{"method": method, "args": args})
	if st == 200 {
		if out != nil {
			var wrap struct {
				Result json.RawMessage `json:"result"`
			}
			if err := json.Unmarshal(body, &wrap); err != nil {
				c.t.Fatalf("%s: %v: %s", method, err, body)
			}
			if err := json.Unmarshal(wrap.Result, out); err != nil {
				c.t.Fatalf("%s: %v: %s", method, err, body)
			}
		}
		return ""
	}
	var e apperr.Error
	_ = json.Unmarshal(body, &e)
	if e.Code == "" {
		c.t.Fatalf("%s: status %d: %s", method, st, body)
	}
	return e.Code
}

func portalFlow(t *testing.T, h *harness) {
	gw := portal.New(h.c, fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, "e2e")
	b := app.New(h.c, gw)
	gw.Bind(b.Receivers(), b.PortalGuard)
	const pw = "portal e2e password"
	if err := gw.SetPassword(pw); err != nil {
		t.Fatal(err)
	}
	if err := gw.Start(portal.Options{Addr: "127.0.0.1:7498"}); err != nil {
		t.Fatal(err)
	}
	defer gw.Close()
	jar, _ := cookiejar.New(nil)
	c := &portalClient{t: t, base: "http://127.0.0.1:7498", http: &http.Client{Jar: jar, Timeout: 2 * time.Minute}}

	if got := c.call(nil, "Projects.List"); got != apperr.PortalSignIn {
		t.Fatalf("signed out call: %s", got)
	}
	if st, _ := c.post("/api/login", map[string]string{"password": "not it at all"}); st != 401 {
		t.Fatalf("wrong password: %d", st)
	}
	time.Sleep(500 * time.Millisecond)
	if st, body := c.post("/api/login", map[string]string{"password": pw}); st != 204 {
		t.Fatalf("login: %d %s", st, body)
	}
	var list []core.ProjectView
	if got := c.call(&list, "Projects.List"); got != "" || len(list) == 0 {
		t.Fatalf("list: %s %d", got, len(list))
	}
	var srvID string
	for _, p := range list {
		if p.Name == "Node App" {
			srvID = p.Target.ServerID
		}
	}
	for _, blocked := range []struct {
		method string
		args   []any
	}{
		{"Projects.InspectFolder", []any{h.dir}},
		{"System.PickFolder", []any{"x"}},
		{"Vault.Reveal", []any{"x"}},
		{"Projects.Create", []any{core.ProjectInput{Name: "Sneaky", SourceType: "local", LocalPath: h.dir, ServerID: srvID}}},
	} {
		if got := c.call(nil, blocked.method, blocked.args...); got != apperr.PortalBlocked {
			t.Errorf("%s over the portal: %q", blocked.method, got)
		}
	}

	// A full deploy from the browser.
	var pv core.ProjectView
	if got := c.call(&pv, "Projects.Create", core.ProjectInput{Name: "Portal Whoami", SourceType: "image", Image: "traefik/whoami:v1.11.0",
		AppPort: 80, HealthcheckPath: "/", ServerID: srvID, Domain: "portal.e2e.test"}); got != "" {
		t.Fatalf("create over the portal: %s", got)
	}
	plain := core.ProjectUpdate{Name: pv.Name, Image: pv.Image, AppPort: 80, HealthcheckPath: "/", ServerID: srvID, Domain: "portal.e2e.test", ServiceName: pv.Target.ServiceName}
	if got := c.call(&pv, "Projects.Update", pv.ID, plain); got != "" {
		t.Fatalf("update over the portal: %s", got)
	}
	var run string
	if got := c.call(&run, "Deploys.Deploy", pv.Target.ID, core.DeployOptions{}); got != "" {
		t.Fatalf("deploy over the portal: %s", got)
	}
	deadline := time.Now().Add(10 * time.Minute)
	for {
		var r store.Run
		if got := c.call(&r, "Deploys.Run", run); got != "" {
			t.Fatal(got)
		}
		if r.Status != "running" {
			if r.Status != "success" {
				lines, _ := h.b.Deploys.RunLog(run)
				t.Fatalf("portal deploy: %s %s\n%s", r.Status, r.ErrorCode, tail(lines, 40))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("portal deploy did not finish")
		}
		time.Sleep(time.Second)
	}
	base := ""
	for _, p := range list {
		if p.Name == "Node App" {
			base = p.URL
		}
	}
	_ = base
	up := core.ProjectUpdate{Name: pv.Name, AppPort: 80, HealthcheckPath: "/", ServerID: srvID, Domain: "portal.e2e.test", ServiceName: pv.Target.ServiceName}
	up.Image = "ghcr.io/someone-else/whoami:v1"
	if got := c.call(nil, "Projects.Update", pv.ID, up); got != apperr.PortalBlocked {
		t.Fatalf("other image over the portal: %q", got)
	}
	up.Image = "traefik/whoami:v1.10.4"
	if got := c.call(nil, "Projects.Update", pv.ID, up); got != "" {
		t.Fatalf("new tag over the portal: %q", got)
	}
	var env core.Env
	if got := c.call(&env, "Projects.Env", list[0].Target.ID); got != "" {
		t.Fatal(got)
	}
	raw, _ := json.Marshal(env)
	if strings.Contains(string(raw), secretValue) {
		t.Fatal("secret value sent to the browser")
	}
	if st, _ := c.post("/api/logout", map[string]string{}); st != 204 {
		t.Fatalf("logout: %d", st)
	}
	if got := c.call(nil, "Projects.List"); got != apperr.PortalSignIn {
		t.Fatalf("after logout: %s", got)
	}
}

func hasProject(list []core.ProjectView, name string) bool {
	for _, p := range list {
		if p.Name == name {
			return true
		}
	}
	return false
}
