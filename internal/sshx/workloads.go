package sshx

import (
	"encoding/json"
	"path"
	"sort"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Workload is something running on a server that Hantra did not deploy:
// a Docker Compose project, a Kamal app, a lone container or a web server
// on the host. Hantra only reads these and never touches them.
type Workload struct {
	Kind    string   `json:"kind"` // compose | kamal | container | web
	Name    string   `json:"name"`
	Detail  string   `json:"detail"` // folder, image or service
	Running int      `json:"running"`
	Total   int      `json:"total"`
	Ports   []string `json:"ports"`
	Domains []string `json:"domains"`
}

// webScript lists running web servers on the host, the domains they serve
// and containers that publish port 80 or 443. It only reads.
const webScript = `for s in nginx caddy apache2 httpd lighttpd; do systemctl is-active --quiet "$s" 2>/dev/null && echo "$s"; done; echo ` + marker +
	`; { grep -hsE '^[[:space:]]*server_name[[:space:]]' /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf | sed 's/^/nginx /';` +
	` grep -hsiE '^[[:space:]]*Server(Name|Alias)[[:space:]]' /etc/apache2/sites-enabled/* /etc/httpd/conf.d/*.conf | sed 's/^/apache /';` +
	` grep -hsE '^[^#[:space:]][^{]*\{[[:space:]]*$' /etc/caddy/Caddyfile | sed 's/^/caddy /'; } 2>/dev/null | head -n 200; echo ` + marker +
	`; docker ps --format '{{.Names}}|{{.Ports}}' 2>/dev/null | grep -E ':(80|443)->' | cut -d'|' -f1; echo ` + marker +
	// Config that does real work: proxying or serving a folder other than
	// the stock welcome page. A fresh nginx or Apache has none of it.
	`; { grep -qsE '^[[:space:]]*(proxy_pass|fastcgi_pass|uwsgi_pass|grpc_pass|return)[[:space:]]' /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf && echo nginx;` +
	` grep -hsE '^[[:space:]]*root[[:space:]]' /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf | grep -vqE '/var/www/html|/usr/share/nginx/html' && echo nginx;` +
	` grep -qsiE '^[[:space:]]*(ProxyPass|Redirect)[[:space:]]' /etc/apache2/sites-enabled/* /etc/httpd/conf.d/*.conf && echo apache2;` +
	` grep -hsiE '^[[:space:]]*DocumentRoot[[:space:]]' /etc/apache2/sites-enabled/* /etc/httpd/conf.d/*.conf | grep -vqiE '/var/www/html' && echo apache2;` +
	` grep -sqE 'reverse_proxy|php_fastcgi|redir' /etc/caddy/Caddyfile && echo caddy; } 2>/dev/null | sort -u`

// WebInfo is what holds ports 80 and 443 besides kamal-proxy.
type WebInfo struct {
	Servers    []string            `json:"servers"`    // active host web servers
	Sites      map[string][]string `json:"sites"`      // web server -> domains
	Containers []string            `json:"containers"` // containers publishing 80/443
	InUse      []string            `json:"inUse"`      // web servers whose config proxies or serves files
}

// Busy reports whether a host web server looks like it serves something,
// so stopping it would take that down.
func (w WebInfo) Busy(server string) bool {
	if len(w.Sites[server]) > 0 {
		return true
	}
	for _, s := range w.InUse {
		if s == server || (s == "apache2" && server == "httpd") {
			return true
		}
	}
	return false
}

func parseWeb(active, sites, containers, inUse string) WebInfo {
	w := WebInfo{Servers: strings.Fields(active), Sites: map[string][]string{}, Containers: strings.Fields(containers), InUse: strings.Fields(inUse)}
	seen := map[string]bool{}
	for _, line := range strings.Split(sites, "\n") {
		f := strings.Fields(strings.NewReplacer(";", " ", ",", " ", "{", " ").Replace(line))
		if len(f) < 2 {
			continue
		}
		srv, rest := f[0], f[1:]
		if srv != "caddy" {
			rest = rest[1:] // the directive itself
		}
		if srv == "apache" {
			srv = "apache2"
		}
		for _, d := range rest {
			d = strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(d), "https://"), "http://")
			if i := strings.LastIndex(d, ":"); i >= 0 && !strings.Contains(d, "]") {
				d = d[:i]
			}
			if !looksLikeDomain(d) || seen[srv+d] {
				continue
			}
			seen[srv+d] = true
			w.Sites[srv] = append(w.Sites[srv], d)
		}
	}
	return w
}

func looksLikeDomain(d string) bool {
	if d == "" || d == "localhost" || d == "_" || !strings.Contains(d, ".") || strings.HasPrefix(d, "$") || strings.HasPrefix(d, "~") {
		return false
	}
	return strings.Trim(d, "abcdefghijklmnopqrstuvwxyz0123456789.-*") == ""
}

type psLine struct {
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	State  string `json:"State"`
	Ports  string `json:"Ports"`
	Labels string `json:"Labels"`
}

// Workloads lists what runs on the server apart from the Kamal services
// named in managed (Hantra's own apps) and Kamal's own helpers.
func Workloads(c *ssh.Client, managed map[string]bool) ([]Workload, error) {
	out, err := Run(c, `docker ps -a --format '{{json .}}' 2>/dev/null; echo `+marker+`; `+webScript)
	if err != nil && out == "" {
		return nil, err
	}
	parts := strings.Split(out, marker)
	for len(parts) < 5 {
		parts = append(parts, "")
	}
	return parseWorkloads(parts[0], parseWeb(parts[1], parts[2], parts[3], parts[4]), managed), nil
}

func parseWorkloads(ps string, web WebInfo, managed map[string]bool) []Workload {
	groups := map[string]*Workload{}
	var order []string
	add := func(key string, w Workload, running bool, ports []string) {
		g, ok := groups[key]
		if !ok {
			g = &w
			g.Ports, g.Domains = []string{}, []string{}
			groups[key] = g
			order = append(order, key)
		}
		g.Total++
		if running {
			g.Running++
		}
		for _, p := range ports {
			if !contains(g.Ports, p) {
				g.Ports = append(g.Ports, p)
			}
		}
	}
	for _, line := range strings.Split(ps, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var p psLine
		if json.Unmarshal([]byte(line), &p) != nil {
			continue
		}
		labels := parseLabels(p.Labels)
		running := p.State == "running"
		ports := publishedPorts(p.Ports)
		name := strings.Split(p.Names, ",")[0]
		switch {
		case name == "kamal-proxy" || strings.HasPrefix(name, "kamal-docker-registry") || strings.HasPrefix(name, "buildx_buildkit"):
			continue
		case labels["com.docker.compose.project"] != "":
			proj := labels["com.docker.compose.project"]
			add("compose:"+proj, Workload{Kind: "compose", Name: proj, Detail: labels["com.docker.compose.project.working_dir"]}, running, ports)
		case labels["service"] != "" && (labels["role"] != "" || labels["destination"] != ""):
			svc := labels["service"]
			if managed[svc] {
				continue
			}
			add("kamal:"+svc, Workload{Kind: "kamal", Name: svc, Detail: imageName(p.Image)}, running, ports)
		default:
			add("container:"+name, Workload{Kind: "container", Name: name, Detail: imageName(p.Image)}, running, ports)
		}
	}
	out := []Workload{}
	for _, k := range order {
		out = append(out, *groups[k])
	}
	for _, s := range web.Servers {
		d := web.Sites[s]
		if d == nil {
			d = []string{}
		}
		out = append(out, Workload{Kind: "web", Name: s, Running: 1, Total: 1, Ports: []string{}, Domains: d})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Running > 0 && out[j].Running == 0 })
	return out
}

func parseLabels(s string) map[string]string {
	m := map[string]string{}
	for _, kv := range strings.Split(s, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[strings.TrimSpace(k)] = v
		}
	}
	return m
}

// publishedPorts turns "0.0.0.0:4000->4000/tcp, [::]:4000->4000/tcp" into
// ["4000"]: the host ports anyone can reach.
func publishedPorts(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		host, _, ok := strings.Cut(strings.TrimSpace(f), "->")
		if !ok {
			continue
		}
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[i+1:]
		}
		if host != "" && !contains(out, host) {
			out = append(out, host)
		}
	}
	return out
}

func imageName(img string) string {
	img = path.Base(img)
	if i := strings.Index(img, "@"); i >= 0 {
		img = img[:i]
	}
	return img
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
