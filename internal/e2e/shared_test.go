//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/core"
)

// TestBehindWebServer deploys next to a site that already owns ports 80 and
// 443: kamal-proxy goes on a local port, the old site keeps answering, and
// the domain only reaches the app once the user adds Hantra's block to
// their web server.
func TestBehindWebServer(t *testing.T) {
	host := os.Getenv("HANTRA_E2E_HOST")
	if host == "" {
		t.Skip("set HANTRA_E2E_HOST to run end-to-end tests")
	}
	h := newHarness(t, host)
	v := startVPS(t, "hantra-e2e-vps4", 2262, 18201)
	if err := h.b.Vault.Setup("passphrase", vaultPass); err != nil {
		t.Fatal(err)
	}
	// The existing site: nginx on the host network, like one installed with apt.
	v.exec(t, `mkdir -p /root/nginx && cat > /root/nginx/default.conf <<'EOF'
server {
    listen 80 default_server;
    server_name _;
    location / { return 200 "old site\n"; }
}
EOF
docker run -d --name site --network host -v /root/nginx:/etc/nginx/conf.d:ro nginx:1.27-alpine >/dev/null`)
	base := fmt.Sprintf("http://%s:%d/", host, v.httpPort)
	if st, body := get(t, base, "anything.e2e.test"); st != 200 || body != "old site\n" {
		t.Fatalf("old site before: %d %q", st, body)
	}

	srv := h.addServer(v, "root", rootPassword)
	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: "Behind Nginx", SourceType: "image", Image: "traefik/whoami:v1.11.0", AppPort: 80, HealthcheckPath: "/",
		ServerID: srv.ID, Domain: "app.e2e.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	tid := pv.Target.ID
	if !pv.Target.SSL {
		t.Fatal("expected HTTPS on by default, to prove shared mode turns it off")
	}
	c := readiness(h, tid)["ports"]
	if c.State != core.CheckFail || c.Code != string(apperr.PortInUse) {
		t.Fatalf("ports with nginx on 80: %+v", c)
	}

	if _, err := h.b.Servers.SetProxyPort(h.ctx, srv.ID, 80); err == nil {
		t.Fatal("a privileged port was accepted")
	}
	if _, err := h.b.Servers.SetProxyPort(h.ctx, srv.ID, core.DefaultSharedPort); err != nil {
		t.Fatal(err)
	}
	if c := readiness(h, tid)["ports"]; c.State != core.CheckOK || c.Note != "shared" {
		t.Fatalf("ports in shared mode: %+v", c)
	}

	// The domain is fake, so skip the DNS check; HTTPS must be off anyway.
	run, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{SkipDNS: true})
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)

	listen := v.exec(t, "docker ps --filter name=kamal-proxy --format '{{.Ports}}'")
	if !strings.Contains(listen, "127.0.0.1:8080->80") || !strings.Contains(listen, "127.0.0.1:8081->443") || strings.Contains(listen, "0.0.0.0") {
		t.Fatalf("kamal-proxy should listen on 127.0.0.1:8080 only:\n%s", listen)
	}
	if out := v.exec(t, "docker ps --format '{{.Names}}'"); !strings.Contains(out, "site") || !strings.Contains(out, "kamal-proxy") {
		t.Fatalf("containers: %s", out)
	}
	// Nothing changed for the old site until the user adds the block.
	if st, body := get(t, base, "app.e2e.test"); st != 200 || body != "old site\n" {
		t.Fatalf("old site after deploy: %d %q", st, body)
	}

	block, err := h.b.Servers.WebServerBlock(context.Background(), tid, "nginx")
	if err != nil || !strings.Contains(block.Config, "server_name app.e2e.test;") {
		t.Fatalf("block: %v %+v", err, block)
	}
	v.exec(t, "cat > /root/nginx/app.conf <<'EOF'\n"+block.Config+"EOF\ndocker exec site nginx -s reload")
	// nginx reloads in the background.
	st, body := 0, ""
	for i := 0; i < 20 && !strings.Contains(body, "Hostname"); i++ {
		time.Sleep(250 * time.Millisecond)
		st, body = get(t, base, "app.e2e.test")
	}
	if st != 200 || !strings.Contains(body, "Hostname") || !strings.Contains(body, "X-Forwarded-Proto: http") {
		t.Fatalf("app through nginx: %d %s", st, body)
	}
	if st, body := get(t, base, "other.e2e.test"); st != 200 || body != "old site\n" {
		t.Fatalf("old site next to the app: %d %q", st, body)
	}

	// Once kamal-proxy runs, moving it would cut off the app.
	if _, err := h.b.Servers.SetProxyPort(h.ctx, srv.ID, 0); code(err) != apperr.ProxyModeLocked {
		t.Fatalf("switching back with the proxy running: %v", err)
	}
	ws, err := h.b.Servers.Workloads(h.ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range ws {
		if w.Name == "site" && w.Kind == "container" {
			found = true
		}
		if w.Kind == "kamal" {
			t.Fatalf("Hantra's own app listed as foreign: %+v", w)
		}
	}
	if !found {
		t.Fatalf("workloads: %+v", ws)
	}

	run, err = h.b.Deploys.Operate(tid, "remove")
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)
	if st, body := get(t, base, "other.e2e.test"); st != 200 || body != "old site\n" {
		t.Fatalf("old site after removing the app: %d %q", st, body)
	}
}
