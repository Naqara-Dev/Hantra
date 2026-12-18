package core

import (
	"bytes"
	"context"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/detect"
	"hantra/internal/kamal"
	"hantra/internal/source"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/sysx"
	"hantra/internal/validate"
	"hantra/internal/vault"
)

type ProjectInput struct {
	Name            string `json:"name"`
	SourceType      string `json:"sourceType"` // local | git | image
	LocalPath       string `json:"localPath"`
	Image           string `json:"image"`
	PendingID       string `json:"pendingId"` // from InspectGit
	GitURL          string `json:"gitUrl"`
	GitBranch       string `json:"gitBranch"`
	GitCredRef      string `json:"gitCredRef"`
	Framework       string `json:"framework"`
	PackageManager  string `json:"packageManager"`
	AppPort         int    `json:"appPort"`
	HealthcheckPath string `json:"healthcheckPath"`
	DockerfileMode  string `json:"dockerfileMode"`
	ServerID        string `json:"serverId"`
	Domain          string `json:"domain"`
	// ImportKamal copies env vars and secrets from the project's own
	// config/deploy.yml and .kamal/secrets.
	ImportKamal bool `json:"importKamal"`
}

type Inspection struct {
	PendingID string             `json:"pendingId"`
	Detect    *detect.Result     `json:"detect"`
	Version   source.VersionInfo `json:"version"`
	Branches  []string           `json:"branches"`
	Existing  *kamal.Imported    `json:"existing"`
}

type ProjectView struct {
	*store.Project
	Target     *store.Target `json:"target"`
	ServerName string        `json:"serverName"`
	ServerHost string        `json:"serverHost"`
	LastRun    *store.Run    `json:"lastRun"`
	URL        string        `json:"url"`
	Dir        string        `json:"dir"`
	FolderOK   bool          `json:"folderOk"`
}

func (c *Core) projectDir(p *store.Project) string {
	if p.SourceType == "git" || p.SourceType == "image" {
		return c.workspace(p.ID)
	}
	return p.LocalPath
}

func siteURL(t *store.Target, s *store.Server) string {
	if t == nil {
		return ""
	}
	if t.Domain != "" {
		if t.SSL {
			return "https://" + t.Domain
		}
		return "http://" + t.Domain
	}
	if s != nil {
		return "http://" + s.Host
	}
	return ""
}

func (c *Core) view(p *store.Project) ProjectView {
	v := ProjectView{Project: p, Dir: c.projectDir(p)}
	v.FolderOK = p.SourceType == "image" || dirExists(v.Dir)
	ts, _ := c.DB.TargetsForProject(p.ID)
	if len(ts) > 0 {
		v.Target = ts[0]
		var srv *store.Server
		if ts[0].ServerID != "" {
			if s, err := c.DB.Server(ts[0].ServerID); err == nil {
				srv = s
				v.ServerName, v.ServerHost = s.Name, s.Host
			}
		}
		v.URL = siteURL(ts[0], srv)
		if runs, err := c.DB.Runs(store.RunFilter{TargetID: ts[0].ID, Limit: 1}); err == nil && len(runs) > 0 {
			v.LastRun = runs[0]
		}
	}
	return v
}

func (c *Core) Projects() ([]ProjectView, error) {
	list, err := c.DB.Projects()
	if err != nil {
		return nil, err
	}
	out := make([]ProjectView, 0, len(list))
	for _, p := range list {
		out = append(out, c.view(p))
	}
	return out, nil
}

func (c *Core) Project(id string) (*ProjectView, error) {
	p, err := c.DB.Project(id)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "project")
	}
	v := c.view(p)
	return &v, nil
}

// InspectFolder runs detection on a local folder.
func (c *Core) InspectFolder(ctx context.Context, path string) (*Inspection, error) {
	path, err := validate.ProjectDir("localPath", path)
	if err != nil {
		return nil, err
	}
	r, err := detect.Detect(path)
	if err != nil {
		return nil, apperr.Wrap(apperr.FolderMissing, err, "path", path)
	}
	in := &Inspection{Detect: r, Version: source.Version(ctx, path, time.Now())}
	if b, err := os.ReadFile(filepath.Join(path, kamal.PathDeploy)); err == nil && !kamal.HasMarker(b) {
		in.Existing, _ = kamal.Import(path)
	}
	return in, nil
}

// gitAuth loads the credential for a remote. A token is only ever sent to
// the host it was saved for.
func (c *Core) gitAuth(credID, rawURL string) (source.Auth, error) {
	repo, err := source.ParseURL(rawURL)
	if err != nil {
		return source.Auth{}, err
	}
	hostKeys, _ := c.DB.GitHostKeys()
	if credID == "" {
		return source.Auth{HostKeys: hostKeys}, nil
	}
	g, err := c.DB.GitCredential(credID)
	if err != nil {
		return source.Auth{}, apperr.Wrap(apperr.NotFound, err, "what", "gitCredential")
	}
	if g.Kind == "token" && !strings.EqualFold(g.Host, repo.HostPort()) {
		return source.Auth{}, validate.Fail("gitCredRef", validate.HostMismatch, "credHost", g.Host, "repoHost", repo.HostPort())
	}
	secret, err := c.Vault.Get(g.SecretRef)
	if err != nil {
		return source.Auth{}, err
	}
	a := source.Auth{HostKeys: hostKeys, CABundle: []byte(g.CACert)}
	if g.Kind == "ssh_key" {
		a.Kind, a.PrivateKey = "ssh_key", secret
		return a, nil
	}
	a.Kind, a.Username, a.Token = "token", g.Username, secret
	return a, nil
}

// TrustGitHost pins the SSH host key of a git server after the user
// confirmed its fingerprint.
func (c *Core) TrustGitHost(host, key string) error {
	h, port, err := validate.HostPort("host", host)
	if err != nil {
		return err
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key)); err != nil || strings.Contains(strings.TrimSpace(key), "\n") {
		return validate.Fail("hostKey", validate.Format)
	}
	id := h
	if port != 0 {
		id = source.HostKeyID(net.JoinHostPort(h, strconv.Itoa(port)))
	}
	return c.DB.SaveGitHostKey(id, strings.TrimSpace(key), sysx.NowMs())
}

// GitBranches lists branches of a remote repo.
func (c *Core) GitBranches(ctx context.Context, url, credID string) ([]string, error) {
	auth, err := c.gitAuth(credID, url)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return source.Branches(ctx, url, auth)
}

// InspectGit clones the repo to a pending workspace and detects it.
func (c *Core) InspectGit(ctx context.Context, url, branch, credID string) (*Inspection, error) {
	auth, err := c.gitAuth(credID, url)
	if err != nil {
		return nil, err
	}
	if _, err := validate.Branch("gitBranch", branch); err != nil {
		return nil, err
	}
	pid := "pending-" + sysx.NewID()
	dir := filepath.Join(c.DataDir, "workspaces", pid)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := source.Sync(ctx, dir, url, branch, auth); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.pending[pid] = dir
	c.mu.Unlock()
	in, err := c.InspectFolder(ctx, dir)
	if err != nil {
		return nil, err
	}
	in.PendingID = pid
	return in, nil
}

func (c *Core) CreateProject(ctx context.Context, in ProjectInput) (*ProjectView, error) {
	if err := c.checkProject(in.SourceType, &in.Name, &in.Framework, &in.PackageManager, in.AppPort, &in.HealthcheckPath, &in.DockerfileMode); err != nil {
		return nil, err
	}
	domain, err := validate.Domain("domain", in.Domain)
	if err != nil {
		return nil, err
	}
	if in.ServerID != "" {
		if _, err := c.Server(in.ServerID); err != nil {
			return nil, validate.Fail("serverId", validate.NotFound)
		}
	}
	if err := c.domainFree("", domain); err != nil {
		return nil, err
	}
	if err := c.projectNameFree("", in.Name); err != nil {
		return nil, err
	}
	id := sysx.NewID()
	p := &store.Project{
		ID: id, Name: in.Name, SourceType: in.SourceType, Framework: in.Framework, PackageManager: in.PackageManager,
		AppPort: in.AppPort, HealthcheckPath: in.HealthcheckPath, DockerfileMode: in.DockerfileMode, CreatedAt: sysx.NowMs(),
	}
	if p.DockerfileMode == "" {
		p.DockerfileMode = "generated"
	}
	switch in.SourceType {
	case "image":
		ref, err := validate.ImageRef("image", in.Image)
		if err != nil {
			return nil, err
		}
		p.Image = ref
	case "local":
		dir, err := validate.ProjectDir("localPath", in.LocalPath)
		if err != nil {
			return nil, err
		}
		p.LocalPath = dir
	case "git":
		u, err := source.CleanURL(in.GitURL)
		if err != nil {
			return nil, err
		}
		branch, err := validate.Branch("gitBranch", in.GitBranch)
		if err != nil {
			return nil, err
		}
		if in.GitCredRef != "" {
			if _, err := c.gitAuth(in.GitCredRef, u); err != nil {
				return nil, err
			}
		}
		p.GitURL, p.GitBranch, p.GitCredRef = u, branch, in.GitCredRef
		c.mu.Lock()
		dir, ok := c.pending[in.PendingID]
		delete(c.pending, in.PendingID)
		c.mu.Unlock()
		if ok {
			if err := os.Rename(dir, c.workspace(id)); err != nil {
				return nil, err
			}
		}
	default:
		return nil, apperr.New(apperr.Invalid, "field", "sourceType")
	}
	var im *kamal.Imported
	if in.ImportKamal {
		dir := p.LocalPath
		if p.SourceType == "git" {
			dir = c.workspace(id)
		}
		im = importKamal(dir)
		if im != nil && len(im.Found) > 0 && !c.Vault.Unlocked() {
			return nil, apperr.New(apperr.VaultLocked)
		}
	}
	if err := c.DB.SaveProject(p); err != nil {
		return nil, err
	}
	t := &store.Target{ID: sysx.NewID(), ProjectID: id, ServerID: in.ServerID, ServiceName: kamal.ServiceName(in.Name),
		Domain: domain, SSL: true, CreatedAt: sysx.NowMs()}
	if im != nil {
		c.applyImport(t, im)
	}
	if err := c.DB.SaveTarget(t); err != nil {
		return nil, err
	}
	return c.Project(id)
}

func (c *Core) serviceUsedBy(serverID, service string) bool {
	if serverID == "" {
		return false
	}
	ts, err := c.DB.TargetsForServer(serverID)
	if err != nil {
		return true
	}
	for _, o := range ts {
		if o.ServiceName == service {
			return true
		}
	}
	return false
}

// importKamal reads a hand written Kamal setup in dir, if there is one.
// A deploy.yml that Hantra wrote itself has nothing new to offer.
func importKamal(dir string) *kamal.Imported {
	b, err := os.ReadFile(filepath.Join(dir, kamal.PathDeploy))
	if err != nil || kamal.HasMarker(b) {
		return nil
	}
	im, err := kamal.Import(dir)
	if err != nil {
		return nil
	}
	return im
}

// applyImport moves env vars, secrets and the app name from an existing
// Kamal setup onto a new target. Entries Hantra would refuse are skipped;
// secrets without a value are kept by name so the Environment tab and the
// readiness check ask for them.
func (c *Core) applyImport(t *store.Target, im *kamal.Imported) {
	t.EnvClear = map[string]string{}
	for k, v := range im.EnvClear {
		if validate.EnvName("envKey", k) == nil && validate.EnvValue("envValue", k, v) == nil {
			t.EnvClear[k] = v
		}
	}
	t.SecretKeys = []string{}
	for _, k := range im.SecretKeys {
		if validate.EnvName("envKey", k) != nil || slices.Contains(t.SecretKeys, k) {
			continue
		}
		if _, clash := t.EnvClear[k]; clash {
			continue
		}
		if v, ok := im.SecretValue(k); ok {
			if validate.EnvValue("envValue", k, v) != nil {
				continue
			}
			if _, err := c.Vault.Put(vault.KindEnvSecret, "target:"+t.ID, k, v, vault.MaskHint(v)); err != nil {
				continue
			}
		}
		t.SecretKeys = append(t.SecretKeys, k)
	}
	// Keeping the app name lets Hantra take over the app Kamal already runs.
	// Another Hantra project on the same server keeps its name.
	if svc, err := validate.ServiceName("serviceName", im.Service); err == nil && svc != "" && !c.serviceUsedBy(t.ServerID, svc) {
		t.ServiceName = svc
	}
	if t.Domain != "" && strings.EqualFold(t.Domain, im.Domain) {
		t.SSL = im.SSL
	}
}

// checkProject validates and normalises the fields shared by create and
// update.
func (c *Core) checkProject(sourceType string, name, framework, pm *string, appPort int, health, mode *string) error {
	var err error
	if *name, err = validate.Text("name", *name, 64); err != nil {
		return err
	}
	if _, err := validate.PortNum("appPort", appPort); err != nil {
		return err
	}
	if *health, err = validate.HealthPath("healthcheckPath", *health); err != nil {
		return err
	}
	if sourceType == "image" {
		*framework, *pm, *mode = detect.Image, "", "generated"
		return nil
	}
	if *mode == "" {
		*mode = "generated"
	}
	if err := validate.OneOf("dockerfileMode", *mode, "generated", "existing"); err != nil {
		return err
	}
	if *mode == "existing" {
		*framework = detect.Dockerfile
		return nil
	}
	if err := validate.OneOf("framework", *framework, detect.Keys()...); err != nil {
		return err
	}
	if st, _ := detect.Lookup(*framework); !st.UsesPM {
		*pm = ""
		return nil
	}
	if *pm == "" {
		*pm = "npm"
	}
	return validate.OneOf("packageManager", *pm, "npm", "pnpm", "yarn", "bun")
}

func (c *Core) projectNameFree(skipID, name string) error {
	list, err := c.DB.Projects()
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.ID != skipID && strings.EqualFold(p.Name, name) {
			return validate.Fail("name", validate.Duplicate)
		}
	}
	return nil
}

// domainFree makes sure no other target already serves the domain.
func (c *Core) domainFree(skipTarget, domain string) error {
	if domain == "" {
		return nil
	}
	var n int
	err := c.DB.DB.QueryRow(`SELECT COUNT(*) FROM targets WHERE domain = ? AND id != ?`, domain, skipTarget).Scan(&n)
	if err != nil {
		return err
	}
	if n > 0 {
		return validate.Fail("domain", validate.Duplicate)
	}
	return nil
}

// serviceFree makes sure two projects on one server never share a Kamal
// service name (they would replace each other).
func (c *Core) serviceFree(skipTarget, serverID, svc string) error {
	var n int
	err := c.DB.DB.QueryRow(`SELECT COUNT(*) FROM targets WHERE server_id = ? AND service_name = ? AND id != ?`, serverID, svc, skipTarget).Scan(&n)
	if err != nil {
		return err
	}
	if n > 0 {
		return validate.Fail("serviceName", validate.Duplicate)
	}
	return nil
}

type ProjectUpdate struct {
	Name            string `json:"name"`
	Framework       string `json:"framework"`
	PackageManager  string `json:"packageManager"`
	AppPort         int    `json:"appPort"`
	HealthcheckPath string `json:"healthcheckPath"`
	DockerfileMode  string `json:"dockerfileMode"`
	GitBranch       string `json:"gitBranch"`
	GitCredRef      string `json:"gitCredRef"`
	LocalPath       string `json:"localPath"`
	Image           string `json:"image"`
	// Target
	ServerID    string `json:"serverId"`
	ServiceName string `json:"serviceName"`
	Domain      string `json:"domain"`
	SSL         bool   `json:"ssl"`
}

func (c *Core) UpdateProject(id string, up ProjectUpdate) (*ProjectView, error) {
	v, err := c.Project(id)
	if err != nil {
		return nil, err
	}
	p := v.Project
	if err := c.checkProject(p.SourceType, &up.Name, &up.Framework, &up.PackageManager, up.AppPort, &up.HealthcheckPath, &up.DockerfileMode); err != nil {
		return nil, err
	}
	if err := c.projectNameFree(id, up.Name); err != nil {
		return nil, err
	}
	domain, err := validate.Domain("domain", up.Domain)
	if err != nil {
		return nil, err
	}
	var svc string
	if v.Target != nil {
		if c.busy(v.Target.ID) {
			return nil, apperr.New(apperr.Busy)
		}
		svc = v.Target.ServiceName
		if strings.TrimSpace(up.ServiceName) != "" {
			if svc, err = validate.ServiceName("serviceName", up.ServiceName); err != nil {
				return nil, err
			}
		}
		if up.ServerID != "" {
			if _, err := c.Server(up.ServerID); err != nil {
				return nil, validate.Fail("serverId", validate.NotFound)
			}
			if err := c.serviceFree(v.Target.ID, up.ServerID, svc); err != nil {
				return nil, err
			}
		}
		if err := c.domainFree(v.Target.ID, domain); err != nil {
			return nil, err
		}
	}
	if p.SourceType == "image" {
		ref, err := validate.ImageRef("image", up.Image)
		if err != nil {
			return nil, err
		}
		p.Image = ref
	} else if p.SourceType == "git" {
		branch, err := validate.Branch("gitBranch", up.GitBranch)
		if err != nil {
			return nil, err
		}
		if up.GitCredRef != "" {
			if _, err := c.gitAuth(up.GitCredRef, p.GitURL); err != nil {
				return nil, err
			}
		}
		p.GitBranch, p.GitCredRef = branch, up.GitCredRef
	} else if strings.TrimSpace(up.LocalPath) != "" {
		dir, err := validate.ProjectDir("localPath", up.LocalPath)
		if err != nil {
			return nil, err
		}
		p.LocalPath = dir
	}
	p.Name = up.Name
	p.Framework, p.PackageManager, p.AppPort = up.Framework, up.PackageManager, up.AppPort
	p.HealthcheckPath, p.DockerfileMode = up.HealthcheckPath, up.DockerfileMode
	if err := c.DB.SaveProject(p); err != nil {
		return nil, err
	}
	t := v.Target
	if t != nil {
		if t.SetupDone && (svc != t.ServiceName || up.ServerID != t.ServerID) {
			// A new service name or server means a fresh setup there.
			t.SetupDone = false
			t.CurrentVersion = ""
		}
		t.ServerID, t.ServiceName, t.Domain, t.SSL = up.ServerID, svc, domain, up.SSL
		if err := c.DB.SaveTarget(t); err != nil {
			return nil, err
		}
	}
	return c.Project(id)
}

// DeleteProject forgets the project. The user's folder is never touched;
// a git workspace (Hantra's own clone) is removed.
func (c *Core) DeleteProject(id string) error {
	v, err := c.Project(id)
	if err != nil {
		return err
	}
	if v.Target != nil {
		c.mu.Lock()
		_, busy := c.byTgt[v.Target.ID]
		c.mu.Unlock()
		if busy {
			return apperr.New(apperr.Busy)
		}
		_ = c.Vault.DeleteScope("target:" + v.Target.ID)
	}
	if v.SourceType == "git" || v.SourceType == "image" {
		_ = os.RemoveAll(c.workspace(id))
	}
	return c.DB.DeleteProject(id)
}

// Environment

type EnvVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type SecretVar struct {
	Key       string `json:"key"`
	Hint      string `json:"hint"`
	UpdatedAt int64  `json:"updatedAt"`
	ID        string `json:"id"`
}

type Env struct {
	Clear   []EnvVar    `json:"clear"`
	Secrets []SecretVar `json:"secrets"`
}

func (c *Core) Env(targetID string) (*Env, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	env := &Env{Clear: []EnvVar{}, Secrets: []SecretVar{}}
	keys := make([]string, 0, len(t.EnvClear))
	for k := range t.EnvClear {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env.Clear = append(env.Clear, EnvVar{Key: k, Value: t.EnvClear[k]})
	}
	items, _ := c.Vault.List("target:" + targetID)
	byName := map[string]vault.Item{}
	for _, it := range items {
		byName[it.Name] = it
	}
	for _, k := range t.SecretKeys {
		it := byName[k]
		env.Secrets = append(env.Secrets, SecretVar{Key: k, Hint: it.Hint, UpdatedAt: it.UpdatedAt, ID: it.ID})
	}
	return env, nil
}

type SecretInput struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	// Keep leaves the stored value untouched (the UI never receives it).
	Keep bool `json:"keep"`
}

type EnvInput struct {
	Clear   []EnvVar      `json:"clear"`
	Secrets []SecretInput `json:"secrets"`
}

func (c *Core) SaveEnv(targetID string, in EnvInput) (*Env, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	if !c.Vault.Unlocked() {
		return nil, apperr.New(apperr.VaultLocked)
	}
	if len(in.Clear)+len(in.Secrets) > 500 {
		return nil, validate.Fail("env", validate.TooLong, "max", "500")
	}
	existing := map[string]bool{}
	if items, err := c.Vault.List("target:" + targetID); err == nil {
		for _, it := range items {
			existing[it.Name] = true
		}
	}
	seen := map[string]bool{}
	clear := map[string]string{}
	for _, e := range in.Clear {
		k := strings.TrimSpace(e.Key)
		if k == "" {
			if e.Value != "" {
				return nil, validate.Fail("envKey", validate.Required)
			}
			continue
		}
		if err := validate.EnvName("envKey", k); err != nil {
			return nil, err
		}
		if seen[k] {
			return nil, validate.Fail("envKey", validate.Duplicate, "key", k)
		}
		if err := validate.EnvValue("envValue", k, e.Value); err != nil {
			return nil, err
		}
		seen[k] = true
		clear[k] = e.Value
	}
	scope := "target:" + targetID
	var keys []string
	for _, s := range in.Secrets {
		k := strings.TrimSpace(s.Key)
		if k == "" {
			if s.Value != "" {
				return nil, validate.Fail("envKey", validate.Required)
			}
			continue
		}
		if err := validate.EnvName("envKey", k); err != nil {
			return nil, err
		}
		if seen[k] {
			return nil, validate.Fail("envKey", validate.Duplicate, "key", k)
		}
		if s.Keep && !existing[k] {
			// Renamed or new secret: the UI must send the value.
			return nil, validate.Fail("envValue", validate.Required, "key", k)
		}
		if !s.Keep {
			if s.Value == "" {
				return nil, validate.Fail("envValue", validate.Required, "key", k)
			}
			if err := validate.EnvValue("envValue", k, s.Value); err != nil {
				return nil, err
			}
		}
		seen[k] = true
		keys = append(keys, k)
	}
	// Validate everything first, then write.
	for _, s := range in.Secrets {
		k := strings.TrimSpace(s.Key)
		if k == "" || s.Keep {
			continue
		}
		if _, err := c.Vault.Put(vault.KindEnvSecret, scope, k, s.Value, vault.MaskHint(s.Value)); err != nil {
			return nil, err
		}
	}
	keep := map[string]bool{}
	for _, k := range keys {
		keep[k] = true
	}
	items, _ := c.Vault.List(scope)
	for _, it := range items {
		if !keep[it.Name] {
			_ = c.Vault.Delete(it.ID)
		}
	}
	if keys == nil {
		keys = []string{}
	}
	t.EnvClear, t.SecretKeys = clear, keys
	if err := c.DB.SaveTarget(t); err != nil {
		return nil, err
	}
	return c.Env(targetID)
}

// RevealSecret returns one project secret value for a short reveal.
func (c *Core) RevealSecret(targetID, key string) (string, error) {
	row, err := c.DB.VaultRowByName("target:"+targetID, key)
	if err != nil {
		return "", apperr.Wrap(apperr.NotFound, err, "what", "secret")
	}
	return c.Vault.Reveal(row.ID)
}

type DotenvEntry struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"isSecret"`
}

// ParseDotenvFile reads a .env file for import. Values stay in memory.
func (c *Core) ParseDotenvFile(path string) ([]DotenvEntry, error) {
	path, err := validate.File("file", path, 1<<20)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, validate.Fail("file", validate.NotFound, "path", path)
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, validate.Fail("file", validate.Format)
	}
	return ParseDotenv(strings.TrimPrefix(string(b), "\ufeff")), nil
}

// ParseDotenvText parses .env text that a browser read from a file.
func (c *Core) ParseDotenvText(text string) ([]DotenvEntry, error) {
	if len(text) > 1<<20 {
		return nil, validate.Fail("file", validate.TooLong, "max", "1048576")
	}
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return nil, validate.Fail("file", validate.Format)
	}
	return ParseDotenv(strings.TrimPrefix(text, "\ufeff")), nil
}

var secretHints = []string{"SECRET", "TOKEN", "PASSWORD", "PASSWD", "PRIVATE", "API_KEY", "APIKEY", "_KEY", "DATABASE_URL", "DSN", "CREDENTIAL", "AUTH"}

func LooksSecret(key string) bool {
	if kamal.IsPublicEnv(key) {
		return false
	}
	u := strings.ToUpper(key)
	for _, h := range secretHints {
		if strings.Contains(u, h) {
			return true
		}
	}
	return false
}

func ParseDotenv(s string) []DotenvEntry {
	var out []DotenvEntry
	seen := map[string]int{}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !kamal.ValidEnvName(k) {
			continue
		}
		if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
			q := v[0]
			body := v[1:]
			// Multi line quoted values.
			for !strings.Contains(body, string(q)) && i+1 < len(lines) {
				i++
				body += "\n" + lines[i]
			}
			if end := strings.LastIndexByte(body, q); end >= 0 {
				body = body[:end]
			}
			if q == '"' {
				body = strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`).Replace(body)
			}
			v = body
		} else if idx := strings.Index(v, " #"); idx >= 0 {
			v = strings.TrimSpace(v[:idx])
		}
		e := DotenvEntry{Key: k, Value: v, IsSecret: LooksSecret(k)}
		if j, ok := seen[k]; ok {
			out[j] = e
			continue
		}
		seen[k] = len(out)
		out = append(out, e)
	}
	return out
}

// Git credentials

func (c *Core) GitCredentials() ([]*store.GitCredential, error) { return c.DB.GitCredentials() }

type GitTokenInput struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Host     string `json:"host"`
	Username string `json:"username"`
	Token    string `json:"token"`
	CACert   string `json:"caCert"`
}

var providers = []string{"github", "gitlab", "bitbucket", "azure", "gitea", "other"}

// normGitHost validates "host" or "host:port" and returns it lower case.
func normGitHost(raw string) (string, error) {
	h, port, err := validate.HostPort("host", raw)
	if err != nil {
		return "", err
	}
	if port == 0 || port == 443 {
		return h, nil
	}
	return source.HostKeyID(net.JoinHostPort(h, strconv.Itoa(port))), nil
}

func checkCACert(pem string) (string, error) {
	pem = strings.TrimSpace(pem)
	if pem == "" {
		return "", nil
	}
	if len(pem) > 64*1024 {
		return "", validate.Fail("caCert", validate.TooLong, "max", "65536")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(pem)) {
		return "", validate.Fail("caCert", validate.Format)
	}
	return pem + "\n", nil
}

func (c *Core) CreateGitToken(in GitTokenInput) (*store.GitCredential, error) {
	if in.Provider == "" {
		in.Provider = "other"
	}
	if err := validate.OneOf("provider", in.Provider, providers...); err != nil {
		return nil, err
	}
	host, err := normGitHost(in.Host)
	if err != nil {
		return nil, err
	}
	token, err := validate.Token("token", in.Token)
	if err != nil {
		return nil, err
	}
	user := strings.TrimSpace(in.Username)
	if user != "" && (len(user) > 256 || strings.ContainsAny(user, " :@/\t\n")) {
		return nil, validate.Fail("username", validate.Format)
	}
	ca, err := checkCACert(in.CACert)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = host
	}
	name, err := validate.Text("name", in.Name, 64)
	if err != nil {
		return nil, err
	}
	if err := c.gitNameFree(name); err != nil {
		return nil, err
	}
	if !c.Vault.Unlocked() {
		return nil, apperr.New(apperr.VaultLocked)
	}
	id := sysx.NewID()
	it, err := c.Vault.Put(vault.KindGitToken, "git:"+id, "token", token, vault.MaskHint(token))
	if err != nil {
		return nil, err
	}
	g := &store.GitCredential{ID: id, Name: name, Kind: "token", Provider: in.Provider, Host: host,
		Username: user, CACert: ca, SecretRef: it.ID, CreatedAt: sysx.NowMs()}
	return g, c.DB.SaveGitCredential(g)
}

type GitKeyInput struct {
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	Host          string `json:"host"`
	KeyPath       string `json:"keyPath"` // empty: generate a new deploy key
	KeyData       string `json:"keyData"` // key file contents, from a browser upload
	KeyPassphrase string `json:"keyPassphrase"`
}

// CreateGitKey makes a new read only deploy key, or imports an existing
// SSH key (for company git servers that only accept personal keys).
func (c *Core) CreateGitKey(in GitKeyInput) (*store.GitCredential, error) {
	if in.Provider == "" {
		in.Provider = "other"
	}
	if err := validate.OneOf("provider", in.Provider, providers...); err != nil {
		return nil, err
	}
	host := ""
	if strings.TrimSpace(in.Host) != "" {
		h, err := normGitHost(in.Host)
		if err != nil {
			return nil, err
		}
		host = h
	}
	name, err := validate.Text("name", in.Name, 64)
	if err != nil {
		return nil, err
	}
	if err := c.gitNameFree(name); err != nil {
		return nil, err
	}
	if !c.Vault.Unlocked() {
		return nil, apperr.New(apperr.VaultLocked)
	}
	comment := "hantra-deploy@" + sysx.Hostname()
	var kp *sshx.KeyPair
	if strings.TrimSpace(in.KeyPath) == "" && in.KeyData == "" {
		kp, err = newDeployKey(comment)
	} else {
		data, rerr := readKey(in.KeyPath, in.KeyData)
		if rerr != nil {
			return nil, rerr
		}
		if len(in.KeyPassphrase) > 1024 {
			return nil, validate.Fail("keyPassphrase", validate.TooLong, "max", "1024")
		}
		kp, err = sshx.ImportKey(data, in.KeyPassphrase, comment)
	}
	if err != nil {
		return nil, err
	}
	id := sysx.NewID()
	it, err := c.Vault.Put(vault.KindGitSSHKey, "git:"+id, "deploy_key", kp.PrivatePEM, kp.Fingerprint)
	if err != nil {
		return nil, err
	}
	g := &store.GitCredential{ID: id, Name: name, Kind: "ssh_key", Provider: in.Provider, Host: host,
		PublicKey: kp.AuthorizedKey, SecretRef: it.ID, CreatedAt: sysx.NowMs()}
	return g, c.DB.SaveGitCredential(g)
}

func (c *Core) gitNameFree(name string) error {
	list, err := c.DB.GitCredentials()
	if err != nil {
		return err
	}
	for _, g := range list {
		if strings.EqualFold(g.Name, name) {
			return validate.Fail("name", validate.Duplicate)
		}
	}
	return nil
}

// ScanGitHost reads the SSH host key of a git server for confirmation.
func (c *Core) ScanGitHost(ctx context.Context, rawURL string) (*sshx.HostKeyInfo, error) {
	r, err := source.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	if r.Scheme != "ssh" {
		return nil, validate.Fail("gitUrl", validate.Scheme)
	}
	port := r.Port
	if port == 0 {
		port = 22
	}
	key, fp, err := source.ScanGitHostKey(ctx, net.JoinHostPort(r.Host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	pk, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(key))
	algo := ""
	if pk != nil {
		algo = pk.Type()
	}
	return &sshx.HostKeyInfo{Key: key, Fingerprint: fp, Algorithm: algo}, nil
}

func (c *Core) DeleteGitCredential(id string) error {
	if _, err := c.DB.DB.Exec(`UPDATE projects SET git_cred_ref = '' WHERE git_cred_ref = ?`, id); err != nil {
		return err
	}
	_ = c.Vault.DeleteScope("git:" + id)
	return c.DB.DeleteGitCredential(id)
}

// EnvFile is a .env file found in a local project's folder.
type EnvFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Keys int    `json:"keys"`
}

// envFileRank puts the files most likely meant for a server first.
func envFileRank(name string) int {
	switch {
	case name == ".env.production":
		return 0
	case name == ".env.production.local":
		return 1
	case name == ".env":
		return 2
	case strings.Contains(name, "example") || strings.Contains(name, "sample") || strings.Contains(name, "template"):
		return 9
	case strings.Contains(name, "test") || strings.Contains(name, "development"):
		return 8
	}
	return 5
}

// EnvFiles lists the .env files in a local project's folder, so they can
// be imported without hunting for hidden files. Only names and key counts
// are returned, never values.
func (c *Core) EnvFiles(targetID string) ([]EnvFile, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	p, err := c.DB.Project(t.ProjectID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "project")
	}
	out := []EnvFile{}
	if p.SourceType != "local" || p.LocalPath == "" {
		return out, nil
	}
	entries, err := os.ReadDir(p.LocalPath)
	if err != nil {
		return out, nil
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || (name != ".env" && !strings.HasPrefix(name, ".env.")) {
			continue
		}
		path := filepath.Join(p.LocalPath, name)
		entries, err := c.ParseDotenvFile(path)
		if err != nil || len(entries) == 0 {
			continue
		}
		out = append(out, EnvFile{Name: name, Path: path, Keys: len(entries)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := envFileRank(out[i].Name), envFileRank(out[j].Name)
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}
