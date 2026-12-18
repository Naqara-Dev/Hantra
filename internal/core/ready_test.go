package core

import (
	"context"
	"os"
	"testing"

	"hantra/internal/apperr"
	"hantra/internal/sshx"
	"hantra/internal/store"
)

func checkOf(r *Readiness, key string) *ReadyCheck {
	for _, c := range r.Checks {
		if c.Key == key {
			return c
		}
	}
	return nil
}

func TestReadinessWithoutServer(t *testing.T) {
	c := newCore(t)
	pv := newProject(t, c, "Site")
	r, err := c.Readiness(context.Background(), pv.Target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Ready {
		t.Fatal("no server must not be ready")
	}
	// appKey only appears for frameworks that need one, secrets only when
	// the project has some.
	if len(r.Checks) != len(readyKeys)-2 {
		t.Fatalf("want every check listed, got %d", len(r.Checks))
	}
	if s := checkOf(r, "server"); s.State != CheckFail || s.Code != string(apperr.ServerNotReady) || s.Fix != "openConfig" {
		t.Fatalf("server: %+v", s)
	}
	for _, k := range []string{"serverDocker", "ports", "disk", "proxy", "dns"} {
		if checkOf(r, k).State != CheckSkip {
			t.Fatalf("%s should be skipped", k)
		}
	}
	if s := checkOf(r, "source"); s.State != CheckOK {
		t.Fatalf("source: %+v", s)
	}
}

func TestReadinessFolderMissingAndVaultLocked(t *testing.T) {
	c := newCore(t)
	pv := newProject(t, c, "Site")
	if err := os.RemoveAll(pv.Project.LocalPath); err != nil {
		t.Fatal(err)
	}
	c.Vault.Lock()
	r, err := c.Readiness(context.Background(), pv.Target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s := checkOf(r, "source"); s.State != CheckFail || s.Code != string(apperr.FolderMissing) {
		t.Fatalf("source: %+v", s)
	}
	if s := checkOf(r, "vault"); s.State != CheckFail || s.Fix != "unlock" {
		t.Fatalf("vault: %+v", s)
	}
	if _, err := c.Readiness(context.Background(), "nope"); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("unknown target: %v", err)
	}
}

func TestServerChecks(t *testing.T) {
	c := &Core{}
	srv := &store.Server{User: "deploy"}
	type want struct{ key, state, note string }
	cases := []struct {
		name  string
		info  sshx.ServerInfo
		setup bool
		want  []want
	}{
		{"fresh root box", sshx.ServerInfo{IsRoot: true, HasCurl: true, DiskTotalMB: 50000, DiskFreeMB: 40000},
			false, []want{{"serverDocker", CheckOK, "willInstall"}, {"ports", CheckOK, ""}, {"disk", CheckOK, ""}, {"proxy", CheckOK, "willInstall"}}},
		{"root without curl", sshx.ServerInfo{IsRoot: true}, false, []want{{"serverDocker", CheckFail, "needsCurl"}, {"disk", CheckSkip, ""}}},
		{"non root without docker", sshx.ServerInfo{}, false, []want{{"serverDocker", CheckFail, "notRoot"}}},
		{"non root not in group", sshx.ServerInfo{DockerVersion: "28.1"}, false, []want{{"serverDocker", CheckFail, "noGroup"}}},
		{"nginx on 80", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true}, false, []want{{"ports", CheckFail, ""}}},
		{"proxy owns 80", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true, Port443: true, ProxyRunning: true}, true, []want{{"ports", CheckOK, ""}, {"proxy", CheckOK, ""}}},
		{"cannot see containers", sshx.ServerInfo{DockerVersion: "28.1", InDockerGroup: false, Port443: true}, false, []want{{"ports", CheckWarn, ""}}},
		{"disk full", sshx.ServerInfo{IsRoot: true, DockerVersion: "28", DockerAccess: true, DiskTotalMB: 20000, DiskFreeMB: 300}, true, []want{{"disk", CheckFail, ""}, {"proxy", CheckWarn, "proxyDown"}}},
		{"disk low", sshx.ServerInfo{IsRoot: true, DockerVersion: "28", DockerAccess: true, DiskTotalMB: 20000, DiskFreeMB: 1500}, true, []want{{"disk", CheckWarn, "diskLow"}}},
	}
	for _, cs := range cases {
		got := map[string]*ReadyCheck{}
		set := func(key, state string, code apperr.Code, note, fix string, params map[string]string) {
			got[key] = &ReadyCheck{Key: key, State: state, Code: string(code), Note: note, Fix: fix, Params: params}
		}
		info := cs.info
		c.serverChecks(&info, srv, &store.Target{SetupDone: cs.setup}, set)
		for _, w := range cs.want {
			g := got[w.key]
			if g == nil || g.State != w.state || g.Note != w.note {
				t.Errorf("%s: %s = %+v, want %s/%s", cs.name, w.key, g, w.state, w.note)
			}
		}
	}
}
