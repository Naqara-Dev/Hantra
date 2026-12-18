package core

import (
	"context"
	"os"
	"strings"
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
		{"something on 80", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true}, false, []want{{"ports", CheckFail, ""}}},
		{"nginx with sites", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true, Port443: true,
			Web: sshx.WebInfo{Servers: []string{"nginx"}, Sites: map[string][]string{"nginx": {"a.example.com", "b.example.com", "c.example.com", "d.example.com"}}}},
			false, []want{{"ports", CheckFail, "webSites"}}},
		{"nginx proxying without names", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true,
			Web: sshx.WebInfo{Servers: []string{"nginx"}, InUse: []string{"nginx"}}}, false, []want{{"ports", CheckFail, "webInUse"}}},
		{"fresh nginx", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true, Web: sshx.WebInfo{Servers: []string{"nginx"}}},
			false, []want{{"ports", CheckFail, "webIdle"}}},
		{"container on 80", sshx.ServerInfo{IsRoot: true, DockerVersion: "28.1", DockerAccess: true, Port80: true, Web: sshx.WebInfo{Containers: []string{"traefik"}}},
			false, []want{{"ports", CheckFail, "container"}}},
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

func TestPortsCheck(t *testing.T) {
	got := map[string]*ReadyCheck{}
	set := func(key, state string, code apperr.Code, note, fix string, params map[string]string) {
		got[key] = &ReadyCheck{Key: key, State: state, Code: string(code), Note: note, Fix: fix, Params: params}
	}
	web := sshx.WebInfo{Servers: []string{"nginx"}, Sites: map[string][]string{"nginx": {"a.example.com", "b.example.com", "c.example.com", "d.example.com"}}}
	busy := &sshx.ServerInfo{IsRoot: true, DockerAccess: true, Port80: true, Port443: true, Web: web, Listening: []string{"22", "80", "443"}}

	portsCheck(busy, &store.Server{ID: "s1"}, set)
	p := got["ports"]
	if p.Fix != "shareProxy" || p.Params["owner"] != "nginx" || p.Params["domains"] != "a.example.com, b.example.com, c.example.com +1" {
		t.Fatalf("direct: %+v", p)
	}

	// Behind nginx: 80/443 being busy is expected.
	portsCheck(busy, &store.Server{ID: "s1", ProxyPort: 8080}, set)
	if p := got["ports"]; p.State != CheckOK || p.Note != "shared" || p.Params["port"] != "8080" || p.Params["owner"] != "nginx" {
		t.Fatalf("shared: %+v", p)
	}
	taken := *busy
	taken.Listening = []string{"80", "443", "8081"}
	portsCheck(&taken, &store.Server{ID: "s1", ProxyPort: 8080}, set)
	if p := got["ports"]; p.State != CheckFail || p.Note != "sharedTaken" || p.Params["port"] != "8081" {
		t.Fatalf("shared taken: %+v", p)
	}
	// Once kamal-proxy runs there, its own ports don't count as taken.
	taken.ProxyRunning = true
	portsCheck(&taken, &store.Server{ID: "s1", ProxyPort: 8080}, set)
	if p := got["ports"]; p.State != CheckOK {
		t.Fatalf("shared running: %+v", p)
	}
}

func TestAllCloudflare(t *testing.T) {
	if !allCloudflare([]string{"104.21.32.1", "172.67.1.2", "2606:4700:3030::6815:2001"}) {
		t.Fatal("cloudflare ips")
	}
	if allCloudflare([]string{"104.21.32.1", "203.0.113.5"}) || allCloudflare([]string{"nope"}) {
		t.Fatal("mixed")
	}
}

func TestWebServerConfig(t *testing.T) {
	n := webServerConfig("nginx", "app.example.com", 8080, false)
	for _, want := range []string{"server_name app.example.com;", "proxy_pass http://127.0.0.1:8080;", "proxy_set_header Host $host;", "X-Forwarded-Proto $scheme"} {
		if !strings.Contains(n, want) {
			t.Fatalf("nginx block lacks %q:\n%s", want, n)
		}
	}
	if strings.Contains(n, "real_ip") {
		t.Fatalf("real IP lines without Cloudflare:\n%s", n)
	}
	if got := webServerConfig("caddy", "app.example.com", 9000, false); got != "app.example.com {\n\treverse_proxy 127.0.0.1:9000\n}\n" {
		t.Fatalf("caddy: %q", got)
	}
	a := webServerConfig("apache2", "app.example.com", 8080, false)
	for _, want := range []string{"ProxyPass / http://127.0.0.1:8080/", "ProxyPreserveHost On", "a2enmod proxy proxy_http headers", "RequestHeader set X-Forwarded-Proto"} {
		if !strings.Contains(a, want) {
			t.Fatalf("apache lacks %q:\n%s", want, a)
		}
	}
}

// Behind Cloudflare the visitor's scheme comes from Cloudflare's header, or
// Flexible mode sends the app into a redirect loop.
func TestWebServerConfigCloudflare(t *testing.T) {
	n := webServerConfig("nginx", "app.example.com", 8080, true)
	for _, want := range []string{"X-Forwarded-Proto $http_x_forwarded_proto;", "real_ip_header CF-Connecting-IP;", "set_real_ip_from 173.245.48.0/20;", "set_real_ip_from 2606:4700::/32;", "whole domain"} {
		if !strings.Contains(n, want) {
			t.Fatalf("nginx block lacks %q:\n%s", want, n)
		}
	}
	if strings.Contains(n, "$scheme") {
		t.Fatalf("nginx still uses $scheme:\n%s", n)
	}
	a := webServerConfig("apache2", "app.example.com", 8080, true)
	if strings.Contains(a, "RequestHeader set X-Forwarded-Proto") || !strings.Contains(a, "a2enmod proxy proxy_http\n") {
		t.Fatalf("apache behind Cloudflare:\n%s", a)
	}
	if c := webServerConfig("caddy", "app.example.com", 8080, true); !strings.Contains(c, "Full (strict)") {
		t.Fatalf("caddy behind Cloudflare:\n%s", c)
	}
	if applyCommand("nginx") != "sudo nginx -t && sudo systemctl reload nginx" || !strings.HasPrefix(applyCommand("apache2"), "sudo apachectl configtest && ") {
		t.Fatal("apply commands")
	}
}
