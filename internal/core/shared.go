package core

import (
	"context"
	"strconv"
	"strings"

	"hantra/internal/apperr"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/validate"
)

// DefaultSharedPort is where kamal-proxy listens, on the server itself,
// when the server's own web server keeps ports 80 and 443.
const DefaultSharedPort = 8080

// SetProxyPort switches how web traffic reaches the apps on a server.
// Port 0 lets kamal-proxy take 80 and 443. Any other port keeps the
// server's web server in front and has kamal-proxy listen on 127.0.0.1 at
// that port (and the next one). The switch is refused once kamal-proxy runs,
// since moving it would cut off the apps already behind it. Hantra never
// edits the web server itself.
func (c *Core) SetProxyPort(ctx context.Context, id string, port int) (*store.Server, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	if port != 0 && (port < 1024 || port > 65534) {
		return nil, validate.Fail("proxyPort", validate.Range, "min", "1024", "max", "65534")
	}
	if port == s.ProxyPort {
		return s, nil
	}
	if c.serverBusy(id) {
		return nil, apperr.New(apperr.Busy)
	}
	cl, err := c.dial(ctx, s, "")
	if err != nil {
		return nil, err
	}
	info, err := sshx.Probe(cl)
	cl.Close()
	if err != nil {
		return nil, apperr.Wrap(apperr.SSHUnreachable, err, "host", s.Host)
	}
	if info.ProxyRunning {
		return nil, apperr.New(apperr.ProxyModeLocked)
	}
	if port > 0 {
		for _, p := range []int{port, port + 1} {
			if info.Listens(p) {
				params := []string{"port", strconv.Itoa(p)}
				if free := freePortPair(info, port+1); free > 0 {
					params = append(params, "free", strconv.Itoa(free))
				}
				return nil, apperr.New(apperr.ProxyPortTaken, params...)
			}
		}
	}
	s.ProxyPort = port
	return s, c.DB.SaveServer(s)
}

// freePortPair finds the first port from start on where both it and the
// next one are free, so the user gets a working suggestion.
func freePortPair(info *sshx.ServerInfo, start int) int {
	for p := max(start, 1024); p < start+500 && p < 65535; p++ {
		if !info.Listens(p) && !info.Listens(p+1) {
			return p
		}
	}
	return 0
}

// ServerWorkloads lists what else runs on the server: apps Hantra did not
// deploy and the host web server. It only reads.
func (c *Core) ServerWorkloads(ctx context.Context, id string) ([]sshx.Workload, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	if !s.KeyInstalled || s.HostKey == "" {
		return []sshx.Workload{}, nil
	}
	managed := map[string]bool{}
	if ts, err := c.DB.TargetsForServer(id); err == nil {
		for _, t := range ts {
			managed[t.ServiceName] = true
		}
	}
	cl, err := c.dial(ctx, s, "")
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	return sshx.Workloads(cl, managed)
}

// WebServerBlock is the config the user adds to the server's own web
// server so a domain reaches kamal-proxy in shared mode. Empty when the
// target has no domain or its server isn't in shared mode.
type WebServerBlock struct {
	Owner      string `json:"owner"`      // nginx | caddy | apache2
	Config     string `json:"config"`     // what to add
	Apply      string `json:"apply"`      // test the config, then reload
	Cloudflare bool   `json:"cloudflare"` // the domain goes through Cloudflare
}

func (c *Core) WebServerBlock(ctx context.Context, targetID, owner string) (*WebServerBlock, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	s, err := c.DB.Server(t.ServerID)
	if err != nil || s.ProxyPort == 0 || t.Domain == "" {
		return &WebServerBlock{}, nil
	}
	if err := validate.OneOf("owner", owner, "nginx", "caddy", "apache2", ""); err != nil {
		return nil, err
	}
	if owner == "" {
		owner = "nginx"
	}
	note, _ := c.DNSStatus(ctx, t.Domain, s.Host)
	cf := note == "behindCloudflare"
	return &WebServerBlock{Owner: owner, Config: webServerConfig(owner, t.Domain, s.ProxyPort, cf), Apply: applyCommand(owner), Cloudflare: cf}, nil
}

// applyCommand checks the config first: if it has a mistake, nothing is
// reloaded and the sites already there keep running.
func applyCommand(owner string) string {
	switch owner {
	case "caddy":
		return "sudo caddy validate --config /etc/caddy/Caddyfile && sudo systemctl reload caddy"
	case "apache2":
		return "sudo apachectl configtest && sudo systemctl reload apache2"
	}
	return "sudo nginx -t && sudo systemctl reload nginx"
}

func webServerConfig(owner, domain string, port int, cloudflare bool) string {
	up := "127.0.0.1:" + strconv.Itoa(port)
	var b strings.Builder
	switch owner {
	case "caddy":
		if cloudflare {
			b.WriteString("# Cloudflare: set SSL/TLS to Full (strict). Caddy sends HTTP to\n")
			b.WriteString("# HTTPS itself, so Flexible would redirect in a loop.\n")
		}
		b.WriteString(domain + " {\n\treverse_proxy " + up + "\n}\n")
	case "apache2":
		if cloudflare {
			b.WriteString("# Needs: sudo a2enmod proxy proxy_http\n")
		} else {
			b.WriteString("# Needs: sudo a2enmod proxy proxy_http headers\n")
		}
		b.WriteString("<VirtualHost *:80>\n")
		b.WriteString("    ServerName " + domain + "\n")
		if cloudflare {
			b.WriteString("    # Cloudflare: Flexible works as is. For Full (strict), add a\n")
			b.WriteString("    # *:443 VirtualHost with the SSL lines from one of your other sites.\n")
			b.WriteString("    # The SSL mode applies to the whole domain: check your other sites first.\n")
		} else {
			b.WriteString("    # For HTTPS, copy the SSL lines from one of your other sites.\n")
		}
		b.WriteString("    ProxyPreserveHost On\n")
		if !cloudflare {
			// Behind Cloudflare its own X-Forwarded-Proto passes through untouched.
			b.WriteString("    RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}\n")
		}
		b.WriteString("    ProxyPass / http://" + up + "/ upgrade=websocket\n")
		b.WriteString("    ProxyPassReverse / http://" + up + "/\n")
		b.WriteString("</VirtualHost>\n")
	default:
		proto := "$scheme"
		b.WriteString("server {\n")
		b.WriteString("    listen 80;\n    listen [::]:80;\n")
		b.WriteString("    server_name " + domain + ";\n")
		if cloudflare {
			// With Flexible, nginx sees plain HTTP; Cloudflare's header says
			// what the visitor used, so the app doesn't redirect in a loop.
			proto = "$http_x_forwarded_proto"
			b.WriteString("    # Cloudflare: Flexible works as is. For Full (strict), add the\n")
			b.WriteString("    # listen 443 and ssl_certificate lines from one of your other sites.\n")
			b.WriteString("    # The SSL mode applies to the whole domain: check your other sites first.\n\n")
			b.WriteString("    # Visitors' real IP instead of Cloudflare's.\n")
			for _, n := range cloudflareNets {
				b.WriteString("    set_real_ip_from " + n.String() + ";\n")
			}
			b.WriteString("    real_ip_header CF-Connecting-IP;\n\n")
		} else {
			b.WriteString("    # For HTTPS, copy the listen 443 and ssl_certificate lines\n    # from one of your other sites.\n\n")
		}
		b.WriteString("    location / {\n")
		b.WriteString("        proxy_pass http://" + up + ";\n")
		b.WriteString("        proxy_http_version 1.1;\n")
		b.WriteString("        proxy_set_header Host $host;\n")
		b.WriteString("        proxy_set_header X-Real-IP $remote_addr;\n")
		b.WriteString("        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
		b.WriteString("        proxy_set_header X-Forwarded-Proto " + proto + ";\n")
		b.WriteString("        proxy_set_header Upgrade $http_upgrade;\n")
		b.WriteString("        proxy_set_header Connection \"upgrade\";\n")
		b.WriteString("        client_max_body_size 100m;\n")
		b.WriteString("    }\n}\n")
	}
	return b.String()
}
