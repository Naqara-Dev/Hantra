package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/dockerx"
	"hantra/internal/events"
	"hantra/internal/kamal"
	"hantra/internal/redact"
	"hantra/internal/source"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/sysx"
	"hantra/internal/templates"
	"hantra/internal/validate"
)

const (
	KindSetup       = "setup"
	KindDeploy      = "deploy"
	KindRollback    = "rollback"
	KindRestart     = "restart"
	KindPrune       = "prune"
	KindLockRelease = "lock_release"
	KindRemove      = "remove"
)

type DeployOptions struct {
	Overwrite bool `json:"overwrite"` // user agreed to replace edited Hantra files
	SkipDNS   bool `json:"skipDns"`
	Adopt     bool `json:"adopt"` // back up a foreign deploy.yml and take over
	// TakeOver confirms that an app on the server with the same service
	// name is this app, deployed before from another computer.
	TakeOver bool `json:"takeOver"`
}

type LogEvent struct {
	RunID string   `json:"runId"`
	Lines []string `json:"lines"`
}

type StageEvent struct {
	RunID  string        `json:"runId"`
	Stage  string        `json:"stage"`
	Stages []store.Stage `json:"stages"`
}

type FinishedEvent struct {
	RunID       string            `json:"runId"`
	TargetID    string            `json:"targetId"`
	ProjectID   string            `json:"projectId"`
	Kind        string            `json:"kind"`
	Status      string            `json:"status"`
	Version     string            `json:"version"`
	ErrorCode   string            `json:"errorCode"`
	ErrorParams map[string]string `json:"errorParams"`
	URL         string            `json:"url"`
}

type job struct {
	project *store.Project
	target  *store.Target
	server  *store.Server
	dir     string
}

func (c *Core) loadJob(targetID string) (*job, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	p, err := c.DB.Project(t.ProjectID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "project")
	}
	if t.ServerID == "" {
		return nil, apperr.New(apperr.ServerNotReady)
	}
	s, err := c.DB.Server(t.ServerID)
	if err != nil {
		return nil, apperr.New(apperr.ServerNotReady)
	}
	if !s.KeyInstalled || s.HostKey == "" {
		return nil, apperr.New(apperr.ServerNotReady, "server", s.Name)
	}
	return &job{project: p, target: t, server: s, dir: c.projectDir(p)}, nil
}

func (c *Core) renderInput(j *job) kamal.Input {
	r, _ := detectSafe(j.dir)
	arch := j.server.Arch
	if arch == "" {
		arch = "amd64" // not probed yet; the readiness check compares it later
	}
	in := kamal.Input{
		Service: j.target.ServiceName, Host: j.server.Host, Domain: j.target.Domain, SSL: j.target.SSL,
		AppPort: j.project.AppPort, HealthPath: j.project.HealthcheckPath, Arch: arch,
		SSHUser: j.server.User, SSHPort: j.server.Port, RegistryPort: j.target.RegistryPort, EnvClear: j.target.EnvClear, SecretKeys: j.target.SecretKeys,
		DockerfileMode: j.project.DockerfileMode, Framework: j.project.Framework, PackageManager: j.project.PackageManager,
		ProxyPort: j.server.ProxyPort,
	}
	if r != nil && j.project.SourceType != "image" {
		in.HasBuild, in.OutputDir, in.NextStandalone, in.Hints = r.HasBuildScript, r.OutputDir, r.NextStandalone, r.Hints
	}
	in.Image = j.project.Image
	return in
}

// PreviewConfig renders the files Hantra would write, for the Advanced tab.
func (c *Core) PreviewConfig(targetID string) (map[string]string, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	p, err := c.DB.Project(t.ProjectID)
	if err != nil {
		return nil, err
	}
	s := &store.Server{Host: "<server>", Port: 22, User: "root", Arch: "amd64"}
	if t.ServerID != "" {
		if sv, err := c.DB.Server(t.ServerID); err == nil {
			s = sv
		}
	}
	files, err := kamal.Render(c.renderInput(&job{project: p, target: t, server: s, dir: c.projectDir(p)}))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = string(f.Content)
	}
	return out, nil
}

func (c *Core) busy(targetID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.byTgt[targetID]
	return ok
}

// Deploy checks what needs the user's decision synchronously (config
// conflicts, DNS) and then starts the deploy in the background. It
// returns the run id.
func (c *Core) Deploy(ctx context.Context, targetID string, opts DeployOptions) (string, error) {
	if !c.Vault.Unlocked() {
		return "", apperr.New(apperr.VaultLocked)
	}
	j, err := c.loadJob(targetID)
	if err != nil {
		return "", err
	}
	if c.busy(targetID) {
		return "", apperr.New(apperr.Busy)
	}
	if err := c.pickRegistryPort(ctx, j); err != nil {
		return "", err
	}
	if j.project.SourceType == "local" {
		if !dirExists(j.dir) {
			return "", apperr.New(apperr.FolderMissing, "path", j.dir)
		}
		if err := c.checkFiles(j, opts); err != nil {
			return "", err
		}
	}
	if j.target.Domain != "" && j.target.SSL && !opts.SkipDNS {
		if err := c.CheckDNS(ctx, j.target.Domain, j.server.Host); err != nil {
			return "", err
		}
	}
	kind := KindDeploy
	if !j.target.SetupDone {
		kind = KindSetup
		if !opts.TakeOver {
			if err := c.checkServiceFree(ctx, j); err != nil {
				return "", err
			}
		}
	}
	return c.start(j, kind, "", opts)
}

func (c *Core) checkFiles(j *job, opts DeployOptions) error {
	files, err := kamal.Render(c.renderInput(j))
	if err != nil {
		return err
	}
	err = kamal.Check(j.dir, files, j.project.ManagedFiles)
	var ae *apperr.Error
	if errors.As(err, &ae) {
		switch {
		case ae.Code == apperr.ConfigEdited && opts.Overwrite:
			return nil
		case ae.Code == apperr.ConfigForeign && opts.Adopt:
			if _, err := kamal.BackupForeign(j.dir, ae.Params["path"]); err != nil {
				return err
			}
			return c.checkFiles(j, opts)
		}
	}
	return err
}

// Rollback starts `kamal rollback VERSION`.
func (c *Core) Rollback(targetID, version string) (string, error) {
	if !c.Vault.Unlocked() {
		return "", apperr.New(apperr.VaultLocked)
	}
	if !versionRe.MatchString(version) {
		return "", validate.Fail("version", validate.Format)
	}
	j, err := c.loadJob(targetID)
	if err != nil {
		return "", err
	}
	if c.busy(targetID) {
		return "", apperr.New(apperr.Busy)
	}
	if !j.target.SetupDone {
		return "", validate.Fail("version", "notDeployed")
	}
	if version == j.target.CurrentVersion {
		return "", validate.Fail("version", "isCurrent")
	}
	versions, err := c.Versions(targetID)
	if err != nil {
		return "", err
	}
	known := false
	for _, r := range versions {
		known = known || r.Version == version
	}
	if !known {
		return "", validate.Fail("version", validate.NotFound)
	}
	// Kamal rolls back only to a version whose container is still on the
	// server; cleaning up removes older ones. Say so before starting.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if cl, err := c.dial(ctx, j.server, ""); err == nil {
		onServer, verr := sshx.AppVersions(cl, j.target.ServiceName)
		cl.Close()
		if verr == nil && !slices.Contains(onServer, version) {
			return "", apperr.New(apperr.VersionGone, "version", version)
		}
	}
	return c.start(j, KindRollback, version, DeployOptions{Overwrite: true})
}

// Operate runs one of the day to day actions.
func (c *Core) Operate(targetID, kind string) (string, error) {
	switch kind {
	case KindRestart, KindPrune, KindLockRelease, KindRemove:
	default:
		return "", apperr.New(apperr.Invalid, "field", "kind")
	}
	if !c.Vault.Unlocked() {
		return "", apperr.New(apperr.VaultLocked)
	}
	j, err := c.loadJob(targetID)
	if err != nil {
		return "", err
	}
	if c.busy(targetID) && kind != KindLockRelease {
		return "", apperr.New(apperr.Busy)
	}
	if !j.target.SetupDone && (kind == KindRestart || kind == KindPrune) {
		return "", validate.Fail("kind", "notDeployed")
	}
	return c.start(j, kind, j.target.CurrentVersion, DeployOptions{Overwrite: true})
}

func newStages(kind string) []store.Stage {
	var keys []string
	switch kind {
	case KindSetup, KindDeploy:
		keys = kamal.Stages
	case KindRollback:
		keys = []string{kamal.StagePrepare, kamal.StageRun, kamal.StageHealth, kamal.StageDone}
	default:
		keys = []string{kamal.StagePrepare, kamal.StageRun, kamal.StageDone}
	}
	out := make([]store.Stage, len(keys))
	for i, k := range keys {
		out[i] = store.Stage{Key: k, Status: "pending"}
	}
	return out
}

// Versions are short SHAs, SHA-timestamp or timestamps (see source.Version).
var versionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func (c *Core) start(j *job, kind, version string, opts DeployOptions) (string, error) {
	run := &store.Run{
		ID: sysx.NewID(), TargetID: j.target.ID, Kind: kind, Version: version, Status: "running",
		Stage: kamal.StagePrepare, Stages: newStages(kind), StartedAt: sysx.NowMs(),
	}
	run.LogPath = c.logPath(run.ID)
	run.Stages[0].Status, run.Stages[0].StartedAt = "running", run.StartedAt
	ctx, cancel := context.WithCancel(context.Background())
	ar := &activeRun{cancel: cancel, run: run}
	// Claim the target atomically, so two clicks never start two runs.
	c.mu.Lock()
	if _, taken := c.byTgt[j.target.ID]; taken && kind != KindLockRelease {
		c.mu.Unlock()
		cancel()
		return "", apperr.New(apperr.Busy)
	}
	c.active[run.ID] = ar
	// A lock release may run next to a stuck deploy. It must not take over
	// the claim, or the deploy's claim would vanish when either one ends.
	if _, taken := c.byTgt[j.target.ID]; !taken {
		c.byTgt[j.target.ID] = run.ID
	}
	c.mu.Unlock()
	if err := c.DB.SaveRun(run); err != nil {
		c.mu.Lock()
		c.release(run)
		c.mu.Unlock()
		cancel()
		return "", err
	}
	go c.execute(ctx, ar, j, opts)
	return run.ID, nil
}

// CancelRun stops a running job.
func (c *Core) CancelRun(runID string) error {
	c.mu.Lock()
	ar, ok := c.active[runID]
	c.mu.Unlock()
	if !ok {
		return apperr.New(apperr.NotFound, "what", "run")
	}
	ar.cancel()
	return nil
}

type ActiveRun struct {
	Run   *store.Run `json:"run"`
	Lines []string   `json:"lines"`
}

// ActiveRunFor returns the running job of a target with its recent lines.
func (c *Core) ActiveRunFor(targetID string) *ActiveRun {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.byTgt[targetID]
	if !ok {
		return nil
	}
	ar := c.active[id]
	if ar == nil {
		return nil
	}
	cp := *ar.run
	return &ActiveRun{Run: &cp, Lines: append([]string(nil), ar.lines...)}
}

func (c *Core) ActiveRuns() []*store.Run {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []*store.Run{}
	for _, ar := range c.active {
		cp := *ar.run
		out = append(out, &cp)
	}
	return out
}

func (c *Core) Run(runID string) (*store.Run, error) {
	r, err := c.DB.Run(runID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "run")
	}
	return r, nil
}

func (c *Core) Runs(f store.RunFilter) ([]*store.Run, error) { return c.DB.Runs(f) }

// RunLog returns the (already redacted) log lines of a run.
func (c *Core) RunLog(runID string) ([]string, error) {
	r, err := c.Run(runID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(r.LogPath)
	if err != nil {
		return []string{}, nil
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n"), nil
}

// Versions lists versions that were deployed successfully, newest first.
func (c *Core) Versions(targetID string) ([]*store.Run, error) {
	runs, err := c.DB.Runs(store.RunFilter{TargetID: targetID, Status: "success", Limit: 100})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []*store.Run{}
	for _, r := range runs {
		if r.Version == "" || seen[r.Version] || (r.Kind != KindDeploy && r.Kind != KindSetup && r.Kind != KindRollback) {
			continue
		}
		seen[r.Version] = true
		out = append(out, r)
	}
	return out, nil
}

// runCtx is the per run state shared by the line handler.
type runCtx struct {
	c       *Core
	ar      *activeRun
	red     *redact.Redactor
	file    *os.File
	mu      sync.Mutex
	pending []string
	code    apperr.Code
	rank    int
	tail    []string
}

func (rc *runCtx) line(raw string) {
	clean := rc.red.String(kamal.StripANSI(raw))
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.file != nil {
		fmt.Fprintln(rc.file, clean)
	}
	rc.pending = append(rc.pending, clean)
	rc.ar.lines = append(rc.ar.lines, clean)
	if len(rc.ar.lines) > 4000 {
		rc.ar.lines = rc.ar.lines[len(rc.ar.lines)-4000:]
	}
	rc.tail = append(rc.tail, clean)
	if len(rc.tail) > 30 {
		rc.tail = rc.tail[1:]
	}
	if s := kamal.StageFor(clean); s != "" {
		rc.advance(s)
	}
	if code := kamal.ErrorFor(clean); code != "" {
		r := rankOf(code)
		if rc.code == "" || r < rc.rank {
			rc.code, rc.rank = code, r
		}
	}
}

func rankOf(code apperr.Code) int {
	order := []apperr.Code{apperr.HostKeyChanged, apperr.SSHAuthFailed, apperr.SSHUnreachable, apperr.DockerNotRunning,
		apperr.DiskFull, apperr.ArchMismatch, apperr.PortInUse, apperr.DeployLocked, apperr.HealthcheckFailed, apperr.BuildFailed}
	for i, c := range order {
		if c == code {
			return i
		}
	}
	return len(order)
}

// advance moves the stepper forward only; must hold rc.mu.
func (rc *runCtx) advance(stage string) {
	run := rc.ar.run
	idx := -1
	cur := -1
	for i, s := range run.Stages {
		if s.Key == stage {
			idx = i
		}
		if s.Key == run.Stage {
			cur = i
		}
	}
	if idx <= cur {
		return
	}
	now := sysx.NowMs()
	for i := cur; i < idx; i++ {
		if i >= 0 && run.Stages[i].Status != "done" {
			run.Stages[i].Status = "done"
			if run.Stages[i].StartedAt == 0 {
				run.Stages[i].StartedAt = now
			}
			run.Stages[i].FinishedAt = now
		}
	}
	run.Stages[idx].Status, run.Stages[idx].StartedAt = "running", now
	run.Stage = stage
	_ = rc.c.DB.SaveRun(run)
	stages := append([]store.Stage(nil), run.Stages...)
	rc.c.Events.Emit(events.DeployStage, StageEvent{RunID: run.ID, Stage: stage, Stages: stages})
}

func (rc *runCtx) flush() {
	rc.mu.Lock()
	lines := rc.pending
	rc.pending = nil
	rc.mu.Unlock()
	if len(lines) > 0 {
		rc.c.Events.Emit(events.DeployLog, LogEvent{RunID: rc.ar.run.ID, Lines: lines})
	}
}

func (rc *runCtx) say(format string, args ...any) {
	rc.line("hantra: " + fmt.Sprintf(format, args...))
}

func (c *Core) execute(ctx context.Context, ar *activeRun, j *job, opts DeployOptions) {
	run := ar.run
	rc := &runCtx{c: c, ar: ar, red: redact.New()}
	if f, err := os.OpenFile(run.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		rc.file = f
	}
	stopFlush := make(chan struct{})
	go func() {
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stopFlush:
				return
			case <-t.C:
				rc.flush()
			}
		}
	}()

	err := c.executeSteps(ctx, rc, j, opts)

	close(stopFlush)
	rc.flush()
	if rc.file != nil {
		rc.file.Close()
	}
	c.finish(rc, j, err)
}

func (c *Core) executeSteps(ctx context.Context, rc *runCtx, j *job, opts DeployOptions) error {
	run := rc.ar.run
	rc.say("%s %s on %s (%s)", run.Kind, j.project.Name, j.server.Name, j.server.Host)

	if err := dockerx.Require(ctx); err != nil {
		return err
	}
	img := c.KamalImage()
	if !dockerx.ImageExists(ctx, img) {
		rc.say("downloading %s", img)
		if err := dockerx.Pull(ctx, img, nil); err != nil {
			return err
		}
	}

	// Source
	if j.project.SourceType == "git" && (run.Kind == KindDeploy || run.Kind == KindSetup) {
		rc.say("fetching %s (%s)", j.project.GitURL, branchOr(j.project.GitBranch))
		auth, err := c.gitAuth(j.project.GitCredRef, j.project.GitURL)
		if err != nil {
			return err
		}
		rc.red.Add(auth.Token, auth.PrivateKey)
		commit, err := source.Sync(ctx, j.dir, j.project.GitURL, j.project.GitBranch, auth)
		if err != nil {
			return err
		}
		rc.say("commit %s", commit)
	}
	if j.project.SourceType == "image" {
		// Nothing to fetch: Kamal builds a one line Dockerfile on top of
		// the image and ships it through the tunnel like any build.
		if err := os.MkdirAll(j.dir, 0o755); err != nil {
			return err
		}
		if run.Kind == KindDeploy || run.Kind == KindSetup {
			rc.say("image %s", j.project.Image)
		}
	}
	if run.Kind == KindDeploy || run.Kind == KindSetup {
		vi := source.Version(ctx, j.dir, time.Now())
		run.Version = vi.Version
		run.CommitInfo = vi.Subject
		if j.project.SourceType == "image" {
			run.CommitInfo = j.project.Image
		}
		_ = c.DB.SaveRun(run)
		rc.say("version %s", vi.Version)
	}
	if run.Kind == KindRollback && run.CommitInfo == "" {
		// Say what goes live again, not only its version number.
		if vs, err := c.Versions(j.target.ID); err == nil {
			for _, r := range vs {
				if r.Version == run.Version && r.CommitInfo != "" {
					run.CommitInfo = r.CommitInfo
					_ = c.DB.SaveRun(run)
					break
				}
			}
		}
	}

	// Server: verify identity with the pinned host key, refresh the facts.
	sshKey, err := c.Vault.Get(j.server.KeyRef)
	if err != nil {
		return err
	}
	rc.red.Add(sshKey)
	rc.say("checking %s", j.server.Host)
	cl, err := c.dial(ctx, j.server, "")
	if err != nil {
		return err
	}
	info, perr := sshx.Probe(cl)
	var taken error
	if perr == nil && run.Kind == KindSetup && !opts.TakeOver {
		taken = c.serviceTaken(cl, info, j.target, run.ID)
	}
	cl.Close()
	if taken != nil {
		return taken
	}
	if perr == nil {
		if info.Arch != "" && info.Arch != j.server.Arch {
			rc.say("server architecture is %s", info.Arch)
		}
		j.server.Arch, j.server.OS = info.Arch, info.OS
		j.server.DockerInstalled, j.server.DockerVersion = info.DockerVersion != "", info.DockerVersion
		j.server.DiskFreeMB, j.server.DiskTotalMB, j.server.RAMMB = info.DiskFreeMB, info.DiskTotalMB, info.RAMMB
		j.server.LastCheckedAt = sysx.NowMs()
		_ = c.DB.SaveServer(j.server)
		if !j.server.DockerInstalled && !info.IsRoot {
			return apperr.New(apperr.RemoteDockerMissing, "user", j.server.User)
		}
		if j.server.DockerInstalled && !info.IsRoot && !info.DockerAccess {
			return apperr.New(apperr.RemoteDockerDenied, "user", j.server.User)
		}
		if info.DiskFreeMB > 0 && info.DiskFreeMB < 512 && (run.Kind == KindDeploy || run.Kind == KindSetup) {
			return apperr.New(apperr.DiskFull, "free", fmt.Sprint(info.DiskFreeMB))
		}
	}

	// Secrets
	env := map[string]string{"HANTRA_SSH_KEY": sshKey}
	for _, k := range j.target.SecretKeys {
		v, err := c.Vault.GetByName("target:"+j.target.ID, k)
		if err != nil {
			return apperr.New(apperr.NotFound, "what", "secret", "name", k)
		}
		env[k] = v
		rc.red.Add(v)
	}

	// Files
	files, err := kamal.Render(c.renderInput(j))
	if err != nil {
		return err
	}
	if !opts.Overwrite && j.project.SourceType == "local" {
		if err := kamal.Check(j.dir, files, j.project.ManagedFiles); err != nil {
			return err
		}
	}
	managed, err := kamal.Write(j.dir, files, j.project.ManagedFiles)
	if err != nil {
		return err
	}
	j.project.ManagedFiles = managed
	_ = c.DB.SaveProject(j.project)

	// Kamal
	home, cleanup, err := c.kamalHome(j.dir, j.target.SecretKeys)
	if err != nil {
		return err
	}
	defer cleanup()
	args := kamalArgs(run.Kind, run.Version, j.target.CurrentVersion)
	rc.say("kamal %s", strings.Join(args, " "))
	code, err := dockerx.Run(ctx, dockerx.RunSpec{
		Name:    "hantra-" + run.ID,
		Image:   img,
		Args:    withConfig(args),
		Mounts:  kamalMounts(j.dir, home),
		Env:     env,
		Network: "host",
		OnLine: func(l string) {
			rc.line(l)
			c.Vault.Touch()
		},
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("kamal exited with status %d", code)
	}
	return nil
}

func branchOr(b string) string {
	if b == "" {
		return "default branch"
	}
	return b
}

func kamalArgs(kind, version, current string) []string {
	// Kamal needs a version for every command and otherwise asks git, which
	// fails for folders that aren't repositories. Before the first good
	// deploy there is no current version; commands that don't start the
	// app (lock release, remove, prune) only use it for naming.
	if current == "" {
		current = "latest"
	}
	withVersion := func(args ...string) []string {
		return append(args, "--version="+current)
	}
	switch kind {
	case KindSetup:
		return []string{"setup", "--version=" + version}
	case KindDeploy:
		return []string{"deploy", "--version=" + version}
	case KindRollback:
		// --version too: without it Kamal reads the version from git before
		// it starts, and a folder that isn't a git repository fails.
		return []string{"rollback", version, "--version=" + version}
	case KindRestart:
		return withVersion("app", "boot")
	case KindPrune:
		return withVersion("prune", "all")
	case KindLockRelease:
		return withVersion("lock", "release")
	case KindRemove:
		// "app remove", never "remove": the latter also deletes kamal-proxy,
		// which every other app on the server goes through.
		return withVersion("app", "remove")
	}
	return nil
}

func (c *Core) finish(rc *runCtx, j *job, err error) {
	run := rc.ar.run
	now := sysx.NowMs()
	run.FinishedAt = now
	ev := FinishedEvent{RunID: run.ID, TargetID: run.TargetID, ProjectID: j.project.ID, Kind: run.Kind, Version: run.Version}
	switch {
	case err == nil:
		run.Status = "success"
		for i := range run.Stages {
			if run.Stages[i].Status != "done" {
				if run.Stages[i].StartedAt == 0 {
					run.Stages[i].StartedAt = now
				}
				run.Stages[i].Status, run.Stages[i].FinishedAt = "done", now
			}
		}
		run.Stage = kamal.StageDone
		switch run.Kind {
		case KindSetup, KindDeploy:
			j.target.SetupDone = true
			j.target.CurrentVersion = run.Version
		case KindRollback:
			j.target.CurrentVersion = run.Version
		case KindRemove:
			j.target.SetupDone = false
			j.target.CurrentVersion = ""
		}
		_ = c.DB.SaveTarget(j.target)
		ev.URL = siteURL(j.target, j.server)
	case errors.Is(err, context.Canceled):
		run.Status = "cancelled"
		run.ErrorCode = string(apperr.DeployCancelled)
		markFailed(run, now)
	default:
		run.Status = "failed"
		ae := apperr.From(err)
		code := ae.Code
		params := map[string]string{}
		for k, v := range ae.Params {
			params[k] = v
		}
		if code == apperr.Unknown && rc.code != "" {
			code = rc.code
		}
		if code == apperr.Unknown {
			switch run.Stage {
			case kamal.StageBuild:
				code = apperr.BuildFailed
			case kamal.StageHealth:
				code = apperr.HealthcheckFailed
			}
		}
		if code == apperr.HealthcheckFailed {
			params["port"] = fmt.Sprint(j.project.AppPort)
			params["path"] = j.project.HealthcheckPath
		}
		if code == apperr.Unknown || code == apperr.GitFailed {
			params["detail"] = rc.red.String(ae.Detail)
		}
		run.ErrorCode = string(code)
		run.ErrorParams = params
		rc.say("failed: %s", code)
		markFailed(run, now)
	}
	_ = c.DB.SaveRun(run)
	rc.flush()
	ev.Status, ev.ErrorCode, ev.ErrorParams = run.Status, run.ErrorCode, run.ErrorParams
	c.mu.Lock()
	c.release(run)
	c.mu.Unlock()
	c.Events.Emit(events.DeployFinished, ev)
}

// release drops a finished run. The target claim is only dropped when it
// still belongs to this run. Callers hold c.mu.
func (c *Core) release(run *store.Run) {
	delete(c.active, run.ID)
	if c.byTgt[run.TargetID] == run.ID {
		delete(c.byTgt, run.TargetID)
	}
}

func markFailed(run *store.Run, now int64) {
	for i := range run.Stages {
		if run.Stages[i].Status == "running" {
			run.Stages[i].Status, run.Stages[i].FinishedAt = "failed", now
		}
	}
}

// App logs

type AppLogEvent struct {
	TargetID string   `json:"targetId"`
	Lines    []string `json:"lines"`
}

// StartAppLogs follows `kamal app logs` until StopAppLogs.
func (c *Core) StartAppLogs(targetID string, lines int) error {
	if !c.Vault.Unlocked() {
		return apperr.New(apperr.VaultLocked)
	}
	j, err := c.loadJob(targetID)
	if err != nil {
		return err
	}
	if !j.target.SetupDone {
		return apperr.New(apperr.ServerNotReady)
	}
	c.StopAppLogs(targetID)
	// The app may print its own secrets; mask them like run logs.
	red := redact.New()
	for _, k := range j.target.SecretKeys {
		if v, err := c.Vault.GetByName("target:"+j.target.ID, k); err == nil {
			red.Add(v)
		}
	}
	if lines <= 0 {
		lines = 200
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.streams[targetID] = cancel
	c.mu.Unlock()
	go func() {
		var mu sync.Mutex
		var buf []string
		done := make(chan struct{})
		go func() {
			t := time.NewTicker(150 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					mu.Lock()
					b := buf
					buf = nil
					mu.Unlock()
					if len(b) > 0 {
						c.Events.Emit(events.AppLog, AppLogEvent{TargetID: targetID, Lines: b})
					}
				}
			}
		}()
		// Hantra's own SSH session, not Kamal: kamal app logs -f shells out
		// to an ssh binary that has neither the key nor the pinned host key.
		cl, runErr := c.dial(ctx, j.server, "")
		if runErr == nil {
			runErr = sshx.FollowLogs(ctx, cl, j.target.ServiceName, j.target.CurrentVersion, lines, func(l string) {
				mu.Lock()
				buf = append(buf, red.String(l))
				mu.Unlock()
			})
			cl.Close()
			if errors.Is(runErr, sshx.ErrNoContainer) {
				runErr = apperr.New(apperr.AppNotRunning)
			}
		}
		close(done)
		mu.Lock()
		rest := buf
		mu.Unlock()
		if len(rest) > 0 {
			c.Events.Emit(events.AppLog, AppLogEvent{TargetID: targetID, Lines: rest})
		}
		c.mu.Lock()
		delete(c.streams, targetID)
		c.mu.Unlock()
		code := ""
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			code = string(apperr.From(runErr).Code)
		}
		c.Events.Emit(events.AppLogEnded, map[string]string{"targetId": targetID, "errorCode": code})
	}()
	return nil
}

func (c *Core) StopAppLogs(targetID string) {
	c.mu.Lock()
	cancel, ok := c.streams[targetID]
	c.mu.Unlock()
	if ok {
		cancel()
	}
}

// kamalHome prepares the folder mounted read-only at /hantra for one Kamal
// run. deploy.yml points hooks_path and secrets_path there, so hooks and
// secrets files that came with a repository never run. The secrets file
// holds names only; values reach Kamal as environment variables.
// kamalHome makes a private folder mounted at /hantra in the Kamal
// container: the secrets file Kamal reads and a copy of deploy.yml that
// points hooks and secrets there. The project's own .kamal folder is never
// used, so a cloned repo can't run scripts on this computer.
func (c *Core) kamalHome(project string, secretKeys []string) (string, func(), error) {
	base := filepath.Join(c.DataDir, "workspaces")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(base, "kamal-")
	if err != nil {
		return "", nil, err
	}
	keys := append([]string(nil), secretKeys...)
	sort.Strings(keys)
	sec, err := templates.Secrets(keys)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "secrets"), sec, 0o600)
	}
	if err == nil {
		var deploy []byte
		if deploy, err = kamal.ReadDeploy(project); err == nil {
			err = os.WriteFile(filepath.Join(dir, "deploy.yml"), kamal.Isolated(deploy, kamalHomeMount), 0o600)
		}
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

const kamalHomeMount = "/hantra"

// withConfig makes Kamal read the isolated deploy.yml and skip hooks.
func withConfig(args []string) []string {
	return append(args, "-c", kamalHomeMount+"/deploy.yml", "--skip-hooks")
}

func kamalMounts(project, home string) [][2]string {
	return [][2]string{{project, "/workdir"}, {home, kamalHomeMount + ":ro"}, {"/var/run/docker.sock", "/var/run/docker.sock"}}
}

// pickRegistryPort settles which local registry port a deploy pushes to.
// Kamal shares one registry container between all its projects on this
// computer and reuses it whatever port it publishes, so a first deploy
// follows the existing one. Later deploys keep their port, because the
// image name on the server includes it and rollbacks depend on that.
func (c *Core) pickRegistryPort(ctx context.Context, j *job) error {
	existing, err := dockerx.RegistryPort(ctx)
	if err != nil {
		return err
	}
	want := j.target.RegistryPort
	switch {
	case j.target.SetupDone:
		// Its images on the server are tagged with this port; keep it.
		if want == 0 {
			want = templates.DefaultRegistryPort // deployed before ports were recorded
		}
	case existing != 0:
		// Every Kamal project on this computer shares one registry.
		want = existing
	case want == 0 || !portFree(want):
		want = freeRegistryPort(portFree)
		if want == 0 {
			return apperr.New(apperr.RegistryPortBusy, "port", fmt.Sprint(templates.DefaultRegistryPort))
		}
	}
	if want != j.target.RegistryPort {
		j.target.RegistryPort = want
		if err := c.DB.SaveTarget(j.target); err != nil {
			return err
		}
	}
	if existing != 0 && existing != want {
		return apperr.New(apperr.RegistryPortTaken, "port", fmt.Sprint(existing), "want", fmt.Sprint(want))
	}
	if existing == 0 && !portFree(want) {
		return apperr.New(apperr.RegistryPortBusy, "port", fmt.Sprint(want))
	}
	return nil
}

// freeRegistryPort picks the local registry port for a new app: 5555 or
// the next free one. 5000 and 7000 are skipped because macOS gives them to
// AirPlay Receiver.
func freeRegistryPort(free func(int) bool) int {
	for p := templates.DefaultRegistryPort; p < templates.DefaultRegistryPort+100; p++ {
		if p != 5000 && p != 7000 && free(p) {
			return p
		}
	}
	return 0
}

// portFree reports whether nothing on this computer listens on the port.
func portFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}
