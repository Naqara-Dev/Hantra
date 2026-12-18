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
				return nil, apperr.New(apperr.PortInUse, "port", strconv.Itoa(p))
			}
		}
	}
	s.ProxyPort = port
	return s, c.DB.SaveServer(s)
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
	Owner  string `json:"owner"` // nginx | caddy | apache2
	Config string `json:"config"`
}

func (c *Core) WebServerBlock(targetID, owner string) (*WebServerBlock, error) {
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
	return &WebServerBlock{Owner: owner, Config: webServerConfig(owner, t.Domain, s.ProxyPort)}, nil
}

func webServerConfig(owner, domain string, port int) string {
	up := "127.0.0.1:" + strconv.Itoa(port)
	var b strings.Builder
	switch owner {
	case "caddy":
		b.WriteString(domain + " {\n\treverse_proxy " + up + "\n}\n")
	case "apache2":
		b.WriteString("<VirtualHost *:80>\n")
		b.WriteString("    ServerName " + domain + "\n")
		b.WriteString("    # For HTTPS, copy the SSL lines from one of your other sites.\n")
		b.WriteString("    ProxyPreserveHost On\n")
		b.WriteString("    RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}\n")
		b.WriteString("    ProxyPass / http://" + up + "/ upgrade=websocket\n")
		b.WriteString("    ProxyPassReverse / http://" + up + "/\n")
		b.WriteString("</VirtualHost>\n")
	default:
		b.WriteString("server {\n")
		b.WriteString("    listen 80;\n    listen [::]:80;\n")
		b.WriteString("    server_name " + domain + ";\n")
		b.WriteString("    # For HTTPS, copy the listen 443 and ssl_certificate lines\n    # from one of your other sites.\n\n")
		b.WriteString("    location / {\n")
		b.WriteString("        proxy_pass http://" + up + ";\n")
		b.WriteString("        proxy_http_version 1.1;\n")
		b.WriteString("        proxy_set_header Host $host;\n")
		b.WriteString("        proxy_set_header X-Real-IP $remote_addr;\n")
		b.WriteString("        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
		b.WriteString("        proxy_set_header X-Forwarded-Proto $scheme;\n")
		b.WriteString("        proxy_set_header Upgrade $http_upgrade;\n")
		b.WriteString("        proxy_set_header Connection \"upgrade\";\n")
		b.WriteString("        client_max_body_size 100m;\n")
		b.WriteString("    }\n}\n")
	}
	return b.String()
}
