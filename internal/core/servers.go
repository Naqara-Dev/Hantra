package core

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/sysx"
	"hantra/internal/validate"
	"hantra/internal/vault"
)

type ServerInput struct {
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	User          string `json:"user"`
	AuthMethod    string `json:"authMethod"` // generate | existing
	KeyPath       string `json:"keyPath"`
	KeyData       string `json:"keyData"` // key file contents, from a browser upload
	KeyPassphrase string `json:"keyPassphrase"`
	HostKey       string `json:"hostKey"` // confirmed by the user after ScanHostKey
}

type ServerView struct {
	*store.Server
	AppCount int `json:"appCount"`
}

func normalizeServer(in *ServerInput) error {
	var err error
	if in.Host, err = validate.Host("host", in.Host); err != nil {
		return err
	}
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Port, err = validate.PortNum("port", in.Port); err != nil {
		return err
	}
	if strings.TrimSpace(in.User) == "" {
		in.User = "root"
	}
	if in.User, err = validate.User("user", in.User); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = in.Host
	}
	if in.Name, err = validate.Text("name", in.Name, 64); err != nil {
		return err
	}
	return nil
}

// duplicateServer reports an existing server with the same address.
func (c *Core) duplicateServer(skipID, host string, port int, user string) error {
	list, err := c.DB.Servers()
	if err != nil {
		return err
	}
	for _, s := range list {
		if s.ID != skipID && strings.EqualFold(s.Host, host) && s.Port == port && s.User == user {
			return validate.Fail("host", validate.Duplicate, "name", s.Name, "hint", "serverAdded")
		}
	}
	return nil
}

func (c *Core) Servers() ([]ServerView, error) {
	list, err := c.DB.Servers()
	if err != nil {
		return nil, err
	}
	out := make([]ServerView, 0, len(list))
	for _, s := range list {
		ts, _ := c.DB.TargetsForServer(s.ID)
		out = append(out, ServerView{Server: s, AppCount: len(ts)})
	}
	return out, nil
}

func (c *Core) Server(id string) (*store.Server, error) {
	s, err := c.DB.Server(id)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "server")
	}
	return s, nil
}

func (c *Core) ScanHostKey(ctx context.Context, host string, port int) (*sshx.HostKeyInfo, error) {
	in := ServerInput{Host: host, Port: port}
	if err := normalizeServer(&in); err != nil {
		return nil, err
	}
	return sshx.ScanHostKey(ctx, in.Host, in.Port)
}

// CreateServer stores a server and its access key in the vault. With an
// existing key it also tests the connection right away.
func (c *Core) CreateServer(ctx context.Context, in ServerInput) (*store.Server, error) {
	if err := normalizeServer(&in); err != nil {
		return nil, err
	}
	if err := validate.OneOf("authMethod", in.AuthMethod, "generate", "existing", ""); err != nil {
		return nil, err
	}
	if in.HostKey == "" {
		return nil, apperr.New(apperr.HostKeyUnknown)
	}
	if err := c.duplicateServer("", in.Host, in.Port, in.User); err != nil {
		return nil, err
	}
	if !c.Vault.Unlocked() {
		return nil, apperr.New(apperr.VaultLocked)
	}
	id := sysx.NewID()
	comment := "hantra@" + sysx.Hostname()
	var kp *sshx.KeyPair
	var err error
	authType := "generated_key"
	if in.AuthMethod == "existing" {
		authType = "existing_key"
		data, rerr := readKey(in.KeyPath, in.KeyData)
		if rerr != nil {
			return nil, rerr
		}
		if len(in.KeyPassphrase) > 1024 {
			return nil, validate.Fail("keyPassphrase", validate.TooLong, "max", "1024")
		}
		kp, err = sshx.ImportKey(data, in.KeyPassphrase, comment)
	} else {
		kp, err = sshx.GenerateKey(comment)
	}
	if err != nil {
		return nil, err
	}
	hk, _, _, _, perr := ssh.ParseAuthorizedKey([]byte(in.HostKey))
	if perr != nil {
		return nil, apperr.New(apperr.Invalid, "field", "hostKey")
	}
	item, err := c.Vault.Put(vault.KindSSHKey, "server:"+id, "access_key", kp.PrivatePEM, kp.Fingerprint)
	if err != nil {
		return nil, err
	}
	srv := &store.Server{
		ID: id, Name: in.Name, Host: in.Host, Port: in.Port, User: in.User, AuthType: authType,
		KeyRef: item.ID, PublicKey: kp.AuthorizedKey, HostKey: in.HostKey, HostFingerprint: ssh.FingerprintSHA256(hk),
		CreatedAt: sysx.NowMs(),
	}
	if err := c.DB.SaveServer(srv); err != nil {
		return nil, err
	}
	if authType == "existing_key" {
		if tested, err := c.TestServer(ctx, id); err == nil {
			return tested, nil
		}
	}
	return srv, nil
}

func (c *Core) signer(s *store.Server) (ssh.Signer, string, error) {
	pem, err := c.Vault.Get(s.KeyRef)
	if err != nil {
		return nil, "", err
	}
	sg, err := sshx.Signer(pem)
	return sg, pem, err
}

func (c *Core) dial(ctx context.Context, s *store.Server, password string) (*ssh.Client, error) {
	t := sshx.Target{Host: s.Host, Port: s.Port, User: s.User, HostKey: s.HostKey, Password: password}
	if password == "" {
		sg, _, err := c.signer(s)
		if err != nil {
			return nil, err
		}
		t.Signer = sg
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return sshx.Dial(ctx, t)
}

// InstallKey logs in once with the password, adds Hantra's public key
// and then tests the key. The password is never stored.
func (c *Core) InstallKey(ctx context.Context, id, password string) (*store.Server, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	if err := validate.Secret("password", password, 1024); err != nil {
		return nil, err
	}
	// The key is checked with the vault right after it is installed; ask
	// for the vault first instead of leaving a key the app can't confirm.
	if !c.Vault.Unlocked() {
		return nil, apperr.New(apperr.VaultLocked)
	}
	cl, err := c.dial(ctx, s, password)
	password = ""
	if apperr.Is(err, apperr.SSHAuthFailed) {
		return nil, apperr.Wrap(apperr.SSHPasswordRejected, err, "user", s.User, "host", s.Host)
	}
	if err != nil {
		return nil, err
	}
	err = sshx.InstallKey(cl, s.PublicKey)
	cl.Close()
	if err != nil {
		return nil, apperr.Wrap(apperr.SSHAuthFailed, err, "host", s.Host)
	}
	return c.TestServer(ctx, id)
}

// TestServer connects with the stored key and refreshes the server facts.
func (c *Core) TestServer(ctx context.Context, id string) (*store.Server, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	cl, err := c.dial(ctx, s, "")
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	info, err := sshx.Probe(cl)
	if err != nil {
		return nil, apperr.Wrap(apperr.SSHUnreachable, err, "host", s.Host)
	}
	s.KeyInstalled = true
	s.OS, s.Arch, s.RAMMB = info.OS, info.Arch, info.RAMMB
	s.DiskFreeMB, s.DiskTotalMB = info.DiskFreeMB, info.DiskTotalMB
	s.DockerInstalled, s.DockerVersion = info.DockerVersion != "", info.DockerVersion
	s.LastCheckedAt = sysx.NowMs()
	if err := c.DB.SaveServer(s); err != nil {
		return nil, err
	}
	return s, nil
}

type ServerUpdate struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
}

func (c *Core) UpdateServer(id string, up ServerUpdate) (*store.Server, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	in := ServerInput{Name: up.Name, Host: up.Host, Port: up.Port, User: up.User}
	if err := normalizeServer(&in); err != nil {
		return nil, err
	}
	if err := c.duplicateServer(id, in.Host, in.Port, in.User); err != nil {
		return nil, err
	}
	if (in.Host != s.Host || in.Port != s.Port || in.User != s.User) && c.serverBusy(id) {
		return nil, apperr.New(apperr.Busy)
	}
	if in.Host != s.Host || in.Port != s.Port {
		// A different machine: its identity must be confirmed again.
		s.HostKey, s.HostFingerprint, s.KeyInstalled = "", "", false
	}
	if in.User != s.User {
		s.KeyInstalled = false
	}
	s.Name, s.Host, s.Port, s.User = in.Name, in.Host, in.Port, in.User
	return s, c.DB.SaveServer(s)
}

// TrustHostKey pins a new host key, used after a reinstall.
func (c *Core) TrustHostKey(id, hostKey string) (*store.Server, error) {
	s, err := c.Server(id)
	if err != nil {
		return nil, err
	}
	hk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(hostKey))
	if err != nil || strings.Count(strings.TrimSpace(hostKey), "\n") > 0 {
		return nil, apperr.New(apperr.Invalid, "field", "hostKey", "reason", validate.Format)
	}
	s.HostKey, s.HostFingerprint = strings.TrimSpace(hostKey), ssh.FingerprintSHA256(hk)
	return s, c.DB.SaveServer(s)
}

func (c *Core) InstallCommand(id string) (string, error) {
	s, err := c.Server(id)
	if err != nil {
		return "", err
	}
	return sshx.InstallCommand(s.PublicKey), nil
}

// DeleteServer removes the server and its key. With revoke it first
// removes Hantra's public key from the server.
func (c *Core) DeleteServer(ctx context.Context, id string, revoke bool) error {
	s, err := c.Server(id)
	if err != nil {
		return err
	}
	if c.serverBusy(id) {
		return apperr.New(apperr.Busy)
	}
	if revoke && s.KeyInstalled {
		cl, err := c.dial(ctx, s, "")
		if err != nil {
			return err
		}
		err = sshx.RemoveKey(cl, s.PublicKey)
		cl.Close()
		if err != nil {
			return apperr.Wrap(apperr.SSHAuthFailed, err, "host", s.Host)
		}
	}
	if err := c.Vault.DeleteScope("server:" + id); err != nil {
		return err
	}
	if _, err := c.DB.DB.Exec(`UPDATE targets SET server_id = '' WHERE server_id = ?`, id); err != nil {
		return err
	}
	return c.DB.DeleteServer(id)
}

type ServerApp struct {
	TargetID    string `json:"targetId"`
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	Domain      string `json:"domain"`
	Version     string `json:"version"`
}

func (c *Core) ServerApps(id string) ([]ServerApp, error) {
	ts, err := c.DB.TargetsForServer(id)
	if err != nil {
		return nil, err
	}
	out := []ServerApp{}
	for _, t := range ts {
		p, err := c.DB.Project(t.ProjectID)
		if err != nil {
			continue
		}
		out = append(out, ServerApp{TargetID: t.ID, ProjectID: p.ID, ProjectName: p.Name, Domain: t.Domain, Version: t.CurrentVersion})
	}
	return out, nil
}

// resolveIPs returns the IPs of a host name or the IP itself.
func resolveIPs(ctx context.Context, host string) []string {
	if ip := net.ParseIP(host); ip != nil {
		return []string{ip.String()}
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return nil
	}
	return ips
}

// CheckDNS verifies the domain resolves to the server.
func (c *Core) CheckDNS(ctx context.Context, domain, serverHost string) error {
	_, err := c.DNSStatus(ctx, domain, serverHost)
	return err
}

// DNSStatus checks where the domain points. A domain proxied by Cloudflare
// resolves to Cloudflare, not the server, and that is fine: the note says
// so, since the origin it forwards to can't be seen from outside.
func (c *Core) DNSStatus(ctx context.Context, domain, serverHost string) (note string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	want := resolveIPs(ctx, serverHost)
	got, err := net.DefaultResolver.LookupHost(ctx, domain)
	ip := ""
	if len(want) > 0 {
		ip = want[0]
	}
	var dnsErr *net.DNSError
	if err != nil && !errors.As(err, &dnsErr) {
		return "", nil // network trouble: do not block the deploy on it
	}
	for _, g := range got {
		for _, w := range want {
			if net.ParseIP(g).Equal(net.ParseIP(w)) {
				return "", nil
			}
		}
	}
	if len(got) > 0 && allCloudflare(got) {
		return "behindCloudflare", nil
	}
	found := strings.Join(got, ", ")
	return "", apperr.New(apperr.DNSNotPointed, "domain", domain, "ip", ip, "found", found)
}

// Cloudflare's published edge ranges (cloudflare.com/ips).
var cloudflareNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
		"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
		"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
		"2a06:98c0::/29", "2c0f:f248::/32",
	} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

func allCloudflare(ips []string) bool {
	for _, s := range ips {
		ip := net.ParseIP(s)
		if ip == nil {
			return false
		}
		in := false
		for _, n := range cloudflareNets {
			if n.Contains(ip) {
				in = true
				break
			}
		}
		if !in {
			return false
		}
	}
	return true
}

// readKey returns a private key from an uploaded file's contents or, on the
// computer itself, from a path.
func readKey(path, data string) ([]byte, error) {
	if data != "" {
		if len(data) > 64*1024 {
			return nil, validate.Fail("keyPath", validate.TooLong, "max", "65536")
		}
		return []byte(data), nil
	}
	p, err := validate.File("keyPath", path, 64*1024)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, apperr.Wrap(apperr.KeyInvalid, err)
	}
	return b, nil
}
