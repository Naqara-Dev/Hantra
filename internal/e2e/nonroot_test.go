//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"hantra/internal/apperr"
	"hantra/internal/core"
)

// TestNonRootUser deploys as a normal user: first without access to Docker,
// which must stop before anything runs, then after joining the docker group.
func TestNonRootUser(t *testing.T) {
	host := os.Getenv("HANTRA_E2E_HOST")
	if host == "" {
		t.Skip("set HANTRA_E2E_HOST to run end-to-end tests")
	}
	h := newHarness(t, host)
	v := startVPS(t, "hantra-e2e-vps3", 2252, 18191)
	if err := h.b.Vault.Setup("passphrase", vaultPass); err != nil {
		t.Fatal(err)
	}
	srv := h.addServer(v, "deploy", "e2e-deploy-password")
	if keys := v.exec(t, "cat /home/deploy/.ssh/authorized_keys"); !strings.HasPrefix(keys, "ssh-") {
		t.Fatalf("key not in the deploy user's file: %q", keys)
	}
	if out := v.exec(t, "cat /root/.ssh/authorized_keys 2>/dev/null; true"); strings.TrimSpace(out) != "" {
		t.Fatalf("root's authorized_keys touched: %q", out)
	}

	pv, err := h.b.Projects.Create(h.ctx, core.ProjectInput{
		Name: "Whoami", SourceType: "image", Image: "traefik/whoami:v1.11.0", AppPort: 80, HealthcheckPath: "/", ServerID: srv.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	tid := pv.Target.ID

	c := readiness(h, tid)["serverDocker"]
	if c.State != core.CheckFail || c.Code != string(apperr.RemoteDockerDenied) {
		t.Fatalf("docker check without the docker group: %+v", c)
	}
	// Without access the deploy stops with the same reason, before Kamal runs.
	got := ""
	run, err := h.b.Deploys.Deploy(h.ctx, tid, core.DeployOptions{})
	if err != nil {
		got = string(code(err))
	} else {
		r := h.wait(run)
		if r.Status != "failed" {
			t.Fatalf("deploy without docker access: %s", r.Status)
		}
		got = r.ErrorCode
	}
	if got != string(apperr.RemoteDockerDenied) {
		t.Fatalf("deploy without docker access stopped with %q", got)
	}

	v.exec(t, "addgroup deploy docker")
	if c := readiness(h, tid)["serverDocker"]; c.State != core.CheckOK {
		t.Fatalf("docker check after joining the group: %+v", c)
	}
	deployOK(t, h, tid)
	base := fmt.Sprintf("http://%s:%d/", host, v.httpPort)
	if st, body := get(t, base, ""); st != 200 || !strings.Contains(body, "Hostname") {
		t.Fatalf("whoami as deploy user: %d %s", st, body)
	}
	run, err = h.b.Deploys.Operate(tid, "remove")
	if err != nil {
		t.Fatal(err)
	}
	h.mustSucceed(run)
	if out := v.exec(t, "docker ps --format '{{.Names}}'"); !strings.Contains(out, "kamal-proxy") || strings.Contains(out, "whoami") {
		t.Fatalf("after remove: %s", out)
	}
}
