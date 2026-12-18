package core

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/dockerx"
	"hantra/internal/source"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/sysx"

	"golang.org/x/crypto/ssh"
)

// Check states. "fail" blocks a deploy, "warn" lets it go with a note,
// "skip" means the check did not apply or could not run because an earlier
// one failed.
const (
	CheckOK   = "ok"
	CheckWarn = "warn"
	CheckFail = "fail"
	CheckSkip = "skip"
)

// ReadyCheck is one line of the pre-deploy checklist. The UI turns Key,
// Code and Note into text; Fix names the action button it should offer.
type ReadyCheck struct {
	Key    string            `json:"key"`
	State  string            `json:"state"`
	Code   string            `json:"code"`
	Note   string            `json:"note"`
	Fix    string            `json:"fix"`
	Params map[string]string `json:"params"`
}

type Readiness struct {
	Ready     bool          `json:"ready"`
	Checks    []*ReadyCheck `json:"checks"`
	CheckedAt int64         `json:"checkedAt"`
}

// Order of the checklist in the UI.
var readyKeys = []string{"laptopDocker", "kamalImage", "vault", "source", "files", "appKey", "secrets", "server", "serverDocker", "service", "ports", "disk", "proxy", "dns"}

func codeOf(err error) (apperr.Code, map[string]string) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code, ae.Params
	}
	return apperr.Unknown, nil
}

// appKeyNames lists, per framework, the env names that hold the key it
// needs to boot. Any one of them is enough.
var appKeyNames = map[string][]string{
	"laravel": {"APP_KEY"},
	"rails":   {"RAILS_MASTER_KEY", "SECRET_KEY_BASE"},
	"phoenix": {"SECRET_KEY_BASE"},
}

func appKeyCheck(framework string, t *store.Target) *ReadyCheck {
	names := appKeyNames[framework]
	if len(names) == 0 {
		return nil
	}
	for _, n := range names {
		if _, ok := t.EnvClear[n]; ok || slices.Contains(t.SecretKeys, n) {
			return &ReadyCheck{Key: "appKey", State: CheckOK, Params: map[string]string{"name": n}}
		}
	}
	return &ReadyCheck{Key: "appKey", State: CheckWarn, Note: "missing", Fix: "openEnv", Params: map[string]string{"name": names[0]}}
}

// Readiness checks everything a deploy of the target needs, on the laptop
// and on the server, without changing anything. It is safe to call often.
func (c *Core) Readiness(ctx context.Context, targetID string) (*Readiness, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	p, err := c.DB.Project(t.ProjectID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "project")
	}
	var srv *store.Server
	if t.ServerID != "" {
		srv, _ = c.DB.Server(t.ServerID)
	}

	var mu sync.Mutex
	checks := map[string]*ReadyCheck{}
	set := func(key, state string, code apperr.Code, note, fix string, params map[string]string) {
		mu.Lock()
		defer mu.Unlock()
		checks[key] = &ReadyCheck{Key: key, State: state, Code: string(code), Note: note, Fix: fix, Params: params}
	}
	fail := func(key string, err error, fix string) {
		code, params := codeOf(err)
		set(key, CheckFail, code, "", fix, params)
	}

	var wg sync.WaitGroup
	// Laptop: Docker and the Kamal image.
	wg.Go(func() {
		st, _ := dockerx.Check(ctx)
		switch {
		case st == nil || !st.Installed:
			set("laptopDocker", CheckFail, apperr.DockerNotInstalled, "", "installDocker", nil)
			set("kamalImage", CheckSkip, "", "", "", nil)
		case !st.Running:
			set("laptopDocker", CheckFail, apperr.DockerNotRunning, "", "openDocker", nil)
			set("kamalImage", CheckSkip, "", "", "", nil)
		default:
			set("laptopDocker", CheckOK, "", "", "", map[string]string{"version": st.ServerVersion})
			img := c.KamalImage()
			if dockerx.ImageExists(ctx, img) {
				set("kamalImage", CheckOK, "", "", "", map[string]string{"image": img})
			} else {
				set("kamalImage", CheckWarn, "", "willDownload", "pullKamal", map[string]string{"image": img})
			}
		}
	})

	// Frameworks that refuse to boot without a key of their own.
	if ch := appKeyCheck(p.Framework, t); ch != nil {
		set(ch.Key, ch.State, apperr.Code(ch.Code), ch.Note, ch.Fix, ch.Params)
	}

	// Secrets named in the config but never given a value, for example
	// ones imported from a Kamal setup that reads a password manager.
	if len(t.SecretKeys) > 0 {
		stored := map[string]bool{}
		if items, err := c.Vault.List("target:" + t.ID); err == nil {
			for _, it := range items {
				stored[it.Name] = true
			}
		}
		var missing []string
		for _, k := range t.SecretKeys {
			if !stored[k] {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			set("secrets", CheckFail, "", "missing", "openEnv", map[string]string{"names": strings.Join(missing, ", "), "n": strconv.Itoa(len(missing))})
		} else {
			set("secrets", CheckOK, "", "", "", map[string]string{"n": strconv.Itoa(len(t.SecretKeys))})
		}
	}

	// Vault.
	if c.Vault.Unlocked() {
		set("vault", CheckOK, "", "", "", nil)
	} else {
		set("vault", CheckFail, apperr.VaultLocked, "", "unlock", nil)
	}

	// Source and the files Hantra writes.
	dir := c.projectDir(p)
	if p.SourceType == "image" {
		set("source", CheckOK, "", "image", "", map[string]string{"image": p.Image})
		set("files", CheckSkip, "", "", "", nil)
	} else if p.SourceType == "git" {
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			auth, err := c.gitAuth(p.GitCredRef, p.GitURL)
			if err != nil {
				fail("source", err, "openConfig")
				return
			}
			branches, err := source.Branches(cctx, p.GitURL, auth)
			if err != nil {
				fail("source", err, "openConfig")
				return
			}
			if p.GitBranch != "" && !slices.Contains(branches, p.GitBranch) {
				set("source", CheckFail, apperr.GitBranchNotFound, "", "openConfig", map[string]string{"branch": p.GitBranch})
				return
			}
			set("source", CheckOK, "", "git", "", map[string]string{"host": source.HostOf(p.GitURL)})
		})
		set("files", CheckSkip, "", "", "", nil)
	} else {
		if !dirExists(dir) {
			set("source", CheckFail, apperr.FolderMissing, "", "openConfig", map[string]string{"path": dir})
			set("files", CheckSkip, "", "", "", nil)
		} else {
			set("source", CheckOK, "", "local", "", map[string]string{"path": dir})
			if srv != nil {
				err := c.checkFiles(&job{project: p, target: t, server: srv, dir: dir}, DeployOptions{})
				if err != nil {
					code, params := codeOf(err)
					set("files", CheckWarn, code, "", "", params)
				} else {
					set("files", CheckOK, "", "", "", nil)
				}
			} else {
				set("files", CheckSkip, "", "", "", nil)
			}
		}
	}

	// The address: where the domain points and, once the app is live, what
	// a visitor actually gets there.
	if srv != nil && t.Domain != "" && (t.SSL || srv.ProxyPort > 0 || t.SetupDone) {
		wg.Go(func() {
			params := map[string]string{"domain": t.Domain}
			note, err := c.DNSStatus(ctx, t.Domain, srv.Host)
			if err != nil {
				code, params := codeOf(err)
				set("dns", CheckWarn, code, "", "", params)
				return
			}
			if t.SetupDone {
				if site := checkSite(ctx, t, srv); !site.OK {
					set("dns", CheckWarn, "", site.Note, "", site.Params)
					return
				}
			} else if note == "behindCloudflare" && t.SSL && srv.ProxyPort == 0 {
				// kamal-proxy will redirect HTTP to HTTPS; Cloudflare's
				// Flexible mode sends HTTP, so the two would loop.
				note = "cloudflareSetup"
			}
			set("dns", CheckOK, "", note, "", params)
		})
	} else {
		set("dns", CheckSkip, "", "", "", nil)
	}

	// Server: reach it with the pinned key, then look around read only.
	serverKeys := []string{"serverDocker", "service", "ports", "disk", "proxy"}
	skipServer := func() {
		for _, k := range serverKeys {
			set(k, CheckSkip, "", "", "", nil)
		}
	}
	switch {
	case srv == nil:
		set("server", CheckFail, apperr.ServerNotReady, "noServer", "openConfig", nil)
		skipServer()
	case !srv.KeyInstalled || srv.HostKey == "":
		set("server", CheckFail, apperr.ServerNotReady, "", "openServer", map[string]string{"server": srv.Name, "serverId": srv.ID})
		skipServer()
	default:
		wg.Go(func() {
			cl, err := c.dial(ctx, srv, "")
			if err != nil {
				code, params := codeOf(err)
				if params == nil {
					params = map[string]string{}
				}
				params["serverId"] = srv.ID
				set("server", CheckFail, code, "", "openServer", params)
				skipServer()
				return
			}
			info, err := sshx.Probe(cl)
			var taken error
			if err == nil {
				taken = c.serviceTaken(cl, info, t, "")
			}
			cl.Close()
			if err != nil {
				set("server", CheckWarn, "", "probeFailed", "", map[string]string{"server": srv.Name})
				skipServer()
				return
			}
			set("server", CheckOK, "", "", "", map[string]string{"server": srv.Name, "host": srv.Host, "os": info.OS, "arch": info.Arch})
			c.saveFacts(srv, info)
			c.serverChecks(info, srv, t, set)
			switch {
			case taken != nil:
				code, params := codeOf(taken)
				set("service", CheckWarn, code, "", "", params)
			case t.SetupDone:
				set("service", CheckSkip, "", "", "", nil)
			default:
				set("service", CheckOK, "", "", "", map[string]string{"service": t.ServiceName})
			}
		})
	}

	wg.Wait()
	out := &Readiness{Ready: true, CheckedAt: sysx.NowMs()}
	for _, k := range readyKeys {
		ch := checks[k]
		if ch == nil && (k == "appKey" || k == "secrets") {
			continue // only shown when they apply
		}
		if ch == nil {
			ch = &ReadyCheck{Key: k, State: CheckSkip}
		}
		if ch.State == CheckFail {
			out.Ready = false
		}
		out.Checks = append(out.Checks, ch)
	}
	return out, nil
}

func (c *Core) saveFacts(s *store.Server, info *sshx.ServerInfo) {
	// Re-read so a rename made while the probe ran is not overwritten.
	cur, err := c.DB.Server(s.ID)
	if err != nil {
		return
	}
	cur.Arch, cur.OS = info.Arch, info.OS
	cur.DockerInstalled, cur.DockerVersion = info.DockerVersion != "", info.DockerVersion
	cur.DiskFreeMB, cur.DiskTotalMB, cur.RAMMB = info.DiskFreeMB, info.DiskTotalMB, info.RAMMB
	cur.LastCheckedAt = sysx.NowMs()
	_ = c.DB.SaveServer(cur)
}

// serverChecks turns the probe into checklist lines. Kept separate so the
// decisions can be unit tested without a server.
func (c *Core) serverChecks(info *sshx.ServerInfo, srv *store.Server, t *store.Target, set func(key, state string, code apperr.Code, note, fix string, params map[string]string)) {
	user := map[string]string{"user": srv.User}
	switch {
	case info.DockerVersion == "" && info.IsRoot && info.HasCurl:
		// Kamal installs Docker itself on the first deploy when logged in as root.
		set("serverDocker", CheckOK, "", "willInstall", "", nil)
	case info.DockerVersion == "" && info.IsRoot:
		set("serverDocker", CheckFail, apperr.RemoteDockerMissing, "needsCurl", "", user)
	case info.DockerVersion == "":
		set("serverDocker", CheckFail, apperr.RemoteDockerMissing, "notRoot", "", user)
	case !info.IsRoot && !info.DockerAccess:
		set("serverDocker", CheckFail, apperr.RemoteDockerDenied, "noGroup", "", user)
	default:
		set("serverDocker", CheckOK, "", "", "", map[string]string{"version": info.DockerVersion})
	}

	portsCheck(info, srv, set)

	free := strconv.Itoa(info.DiskFreeMB)
	switch {
	case info.DiskTotalMB == 0:
		set("disk", CheckSkip, "", "", "", nil)
	case info.DiskFreeMB < 512:
		set("disk", CheckFail, apperr.DiskFull, "", "prune", map[string]string{"free": free})
	case info.DiskFreeMB < 2048:
		set("disk", CheckWarn, "", "diskLow", "prune", map[string]string{"free": free})
	default:
		set("disk", CheckOK, "", "", "", map[string]string{"free": free})
	}

	switch {
	case info.ProxyRunning:
		set("proxy", CheckOK, "", "", "", nil)
	case t.SetupDone:
		set("proxy", CheckWarn, "", "proxyDown", "", nil)
	default:
		set("proxy", CheckOK, "", "willInstall", "", nil)
	}
}

// portsCheck works out whether kamal-proxy can take the web ports and,
// when something else holds them, who it is. It never suggests stopping a
// web server that still serves sites: that would take them offline.
func portsCheck(info *sshx.ServerInfo, srv *store.Server, set func(key, state string, code apperr.Code, note, fix string, params map[string]string)) {
	// Behind the server's own web server, kamal-proxy only needs its two
	// local ports.
	if p := srv.ProxyPort; p > 0 {
		params := map[string]string{"port": strconv.Itoa(p), "owner": webOwner(info)}
		switch {
		case info.ProxyRunning:
			set("ports", CheckOK, "", "shared", "", params)
		case info.Listens(p) || info.Listens(p+1):
			taken := p
			if !info.Listens(p) {
				taken = p + 1
			}
			set("ports", CheckFail, apperr.PortInUse, "sharedTaken", "openServer", map[string]string{"port": strconv.Itoa(taken), "serverId": srv.ID})
		default:
			set("ports", CheckOK, "", "shared", "", params)
		}
		return
	}

	busy := []string{}
	if info.Port80 {
		busy = append(busy, "80")
	}
	if info.Port443 {
		busy = append(busy, "443")
	}
	if info.ProxyRunning || len(busy) == 0 {
		set("ports", CheckOK, "", "", "", nil)
		return
	}
	params := map[string]string{"port": busy[0], "serverId": srv.ID}
	for _, w := range info.Web.Servers {
		params["owner"] = w
		if d := info.Web.Sites[w]; len(d) > 0 {
			params["domains"] = joinShort(d, 3)
			set("ports", CheckFail, apperr.PortInUse, "webSites", "shareProxy", params)
			return
		}
		if info.Web.Busy(w) {
			set("ports", CheckFail, apperr.PortInUse, "webInUse", "shareProxy", params)
			return
		}
	}
	if len(info.Web.Servers) > 0 {
		// Only a welcome page: stopping it is safe, or share it anyway.
		set("ports", CheckFail, apperr.PortInUse, "webIdle", "shareProxy", params)
		return
	}
	if len(info.Web.Containers) > 0 {
		params["name"] = joinShort(info.Web.Containers, 2)
		set("ports", CheckFail, apperr.PortInUse, "container", "", params)
		return
	}
	if !info.IsRoot && !info.DockerAccess {
		// We cannot see containers, so we cannot tell who holds the port.
		set("ports", CheckWarn, apperr.PortInUse, "", "", params)
		return
	}
	set("ports", CheckFail, apperr.PortInUse, "", "", params)
}

// webOwner names the web server in front of kamal-proxy in shared mode.
func webOwner(info *sshx.ServerInfo) string {
	if len(info.Web.Servers) > 0 {
		return info.Web.Servers[0]
	}
	return "nginx"
}

// joinShort lists the first n items and how many more there are.
func joinShort(list []string, n int) string {
	if len(list) <= n {
		return strings.Join(list, ", ")
	}
	return strings.Join(list[:n], ", ") + " +" + strconv.Itoa(len(list)-n)
}

// serviceTaken stops a first deploy from replacing another Kamal app on
// the server that happens to use the same service name. Containers left by
// an earlier attempt of this same target don't count. When the server
// can't be asked, it says nothing and the deploy goes ahead as before.
func (c *Core) serviceTaken(cl *ssh.Client, info *sshx.ServerInfo, t *store.Target, exceptRun string) error {
	if t.SetupDone || info.DockerVersion == "" || !(info.IsRoot || info.DockerAccess) {
		return nil
	}
	if c.triedBefore(t.ID, exceptRun) {
		return nil
	}
	used, err := sshx.ServiceInUse(cl, t.ServiceName)
	if err != nil || !used {
		return nil
	}
	return apperr.New(apperr.ServiceTaken, "service", t.ServiceName)
}

// triedBefore reports whether Hantra already ran setup or a deploy for the
// target, so containers with its service name may be its own.
func (c *Core) triedBefore(targetID, exceptRun string) bool {
	runs, err := c.DB.Runs(store.RunFilter{TargetID: targetID, Limit: 200})
	if err != nil {
		return true
	}
	for _, r := range runs {
		if r.ID != exceptRun && (r.Kind == KindSetup || r.Kind == KindDeploy || r.Kind == KindRollback) {
			return true
		}
	}
	return false
}

// checkServiceFree asks the server before a first deploy, so the UI can
// ask "is this your app?" instead of failing halfway through a run.
func (c *Core) checkServiceFree(ctx context.Context, j *job) error {
	if c.triedBefore(j.target.ID, "") {
		return nil
	}
	cl, err := c.dial(ctx, j.server, "")
	if err != nil {
		return nil // the run reports connection problems with full context
	}
	defer cl.Close()
	info, err := sshx.Probe(cl)
	if err != nil {
		return nil
	}
	return c.serviceTaken(cl, info, j.target, "")
}
