package sshx

import (
	"reflect"
	"strings"
	"testing"
)

// What a server that already runs a Docker Compose app behind nginx
// prints, made up but shaped like a real one.
const psFixture = `{"Image":"shop-shop","Labels":"com.docker.compose.project=shop,com.docker.compose.project.working_dir=/home/ubuntu/shop,com.docker.compose.service=shop","Names":"shop-shop-1","Ports":"0.0.0.0:4000->4000/tcp, [::]:4000->4000/tcp","State":"running"}
{"Image":"shop-worker","Labels":"com.docker.compose.project=shop,com.docker.compose.project.working_dir=/home/ubuntu/shop","Names":"shop-worker-1","Ports":"0.0.0.0:4001->4000/tcp","State":"running"}
{"Image":"postgres:17","Labels":"com.docker.compose.project=shop,com.docker.compose.project.working_dir=/home/ubuntu/shop","Names":"shop-postgres-1","Ports":"5432/tcp","State":"running"}
{"Image":"curlimages/curl:8.11.1","Labels":"com.docker.compose.project=shop","Names":"shop-cron-1","Ports":"","State":"exited"}
{"Image":"basecamp/kamal-proxy:v0.9.0","Labels":"","Names":"kamal-proxy","Ports":"0.0.0.0:80->80/tcp","State":"running"}
{"Image":"localhost:5555/shop:abc","Labels":"service=shop,role=web,destination=","Names":"shop-web-abc","Ports":"","State":"running"}
{"Image":"ghcr.io/acme/blog:1","Labels":"service=blog,role=web","Names":"blog-web-1","Ports":"","State":"running"}
{"Image":"redis:7","Labels":"","Names":"cache","Ports":"127.0.0.1:6379->6379/tcp","State":"running"}
not json`

const sitesFixture = `nginx     server_name shop.example.org www.shop.example.org;
nginx     server_name _;
nginx     server_name shop.example.com www.shop.example.com;
apache ServerName old.example.com:80
caddy example.org, www.example.org {
caddy :80 {`

func TestParseWorkloads(t *testing.T) {
	web := parseWeb("nginx\n", sitesFixture, "", "nginx\n")
	got := parseWorkloads(psFixture, web, map[string]bool{"shop": true})
	if len(got) != 4 {
		t.Fatalf("want compose, kamal, container, web; got %+v", got)
	}
	c := got[0]
	if c.Kind != "compose" || c.Name != "shop" || c.Detail != "/home/ubuntu/shop" || c.Running != 3 || c.Total != 4 {
		t.Fatalf("compose: %+v", c)
	}
	if !reflect.DeepEqual(c.Ports, []string{"4000", "4001"}) {
		t.Fatalf("ports: %v", c.Ports)
	}
	if got[1].Kind != "kamal" || got[1].Name != "blog" || got[1].Detail != "blog:1" {
		t.Fatalf("kamal: %+v", got[1])
	}
	if got[2].Kind != "container" || got[2].Name != "cache" || got[2].Ports[0] != "6379" {
		t.Fatalf("container: %+v", got[2])
	}
	w := got[3]
	if w.Kind != "web" || w.Name != "nginx" {
		t.Fatalf("web: %+v", w)
	}
	want := []string{"shop.example.org", "www.shop.example.org", "shop.example.com", "www.shop.example.com"}
	if !reflect.DeepEqual(w.Domains, want) {
		t.Fatalf("domains: %v", w.Domains)
	}
	if !reflect.DeepEqual(web.Sites["apache2"], []string{"old.example.com"}) || !reflect.DeepEqual(web.Sites["caddy"], []string{"example.org", "www.example.org"}) {
		t.Fatalf("sites: %v", web.Sites)
	}
	if !web.Busy("nginx") || !web.Busy("caddy") || web.Busy("lighttpd") {
		t.Fatal("busy")
	}
}

func TestWebIdle(t *testing.T) {
	// A fresh nginx with only the welcome page.
	web := parseWeb("nginx", "nginx server_name _;", "", "")
	if web.Busy("nginx") || len(web.Sites) != 0 {
		t.Fatalf("%+v", web)
	}
}

func TestProbeWeb(t *testing.T) {
	sections := []string{"x86_64", "", "", "", "Docker version 29.1.2, build x", "1000", "ubuntu docker", "ok", "0.0.0.0:22 0.0.0.0:80 [::]:443 127.0.0.1:4000 *:8080", "yes", "nginx", "nginx server_name a.example.com;", "", "nginx"}
	info := ParseProbe(strings.Join(sections, "\n"+marker+"\n"))
	if !info.Port80 || !info.Port443 || !info.HasCurl {
		t.Fatalf("%+v", info)
	}
	if !info.Listens(4000) || !info.Listens(8080) || info.Listens(8081) {
		t.Fatalf("listening: %v", info.Listening)
	}
	if !reflect.DeepEqual(info.Web.Servers, []string{"nginx"}) || !info.Web.Busy("nginx") {
		t.Fatalf("web: %+v", info.Web)
	}
}
