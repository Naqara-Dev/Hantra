// Package app exposes thin services to the Wails frontend. Each method
// forwards to package core; errors leave as {code, params} JSON.
package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/dockerx"
	"hantra/internal/events"
	"hantra/internal/folders"
	"hantra/internal/portal"
	"hantra/internal/sshx"
	"hantra/internal/store"
	"hantra/internal/vault"
)

// Version is set at build time with -ldflags "-X hantra/internal/app.Version=...".
var Version = "0.1.0-dev"

func init() {
	application.RegisterEvent[core.LogEvent](events.DeployLog)
	application.RegisterEvent[core.StageEvent](events.DeployStage)
	application.RegisterEvent[core.FinishedEvent](events.DeployFinished)
	application.RegisterEvent[core.AppLogEvent](events.AppLog)
	application.RegisterEvent[map[string]string](events.AppLogEnded)
	application.RegisterEvent[dockerx.PullProgress](events.PullProgress)
	application.RegisterEvent[core.MCPApproval](events.MCPApproval)
	application.RegisterEvent[string](events.MCPApprovalGone)
	application.RegisterEvent[core.MCPStarted](events.MCPStarted)
}

func marshalError(err error) []byte {
	b, _ := json.Marshal(apperr.From(err))
	return b
}

// Bundle holds one instance of every service, shared by the desktop
// window and the web portal.
type Bundle struct {
	System   *System
	Vault    *Vault
	Servers  *Servers
	Projects *Projects
	Deploys  *Deploys
}

// New creates the services. p may be nil when there is no portal.
func New(c *core.Core, p *portal.Manager) *Bundle {
	return &Bundle{System: &System{c: c, portal: p}, Vault: &Vault{c: c}, Servers: &Servers{c: c},
		Projects: &Projects{c: c}, Deploys: &Deploys{c: c}}
}

// Services returns every service for Wails.
func (b *Bundle) Services() []application.Service {
	opts := application.ServiceOptions{MarshalError: marshalError}
	return []application.Service{
		application.NewServiceWithOptions(b.System, opts),
		application.NewServiceWithOptions(b.Vault, opts),
		application.NewServiceWithOptions(b.Servers, opts),
		application.NewServiceWithOptions(b.Projects, opts),
		application.NewServiceWithOptions(b.Deploys, opts),
	}
}

// Receivers returns the same services by name for the web portal.
func (b *Bundle) Receivers() map[string]any {
	return map[string]any{"System": b.System, "Vault": b.Vault, "Servers": b.Servers, "Projects": b.Projects,
		"Deploys": b.Deploys}
}

// System: status, settings, dialogs.
type System struct {
	c        *core.Core
	portal   *portal.Manager
	pullMu   sync.Mutex
	pullStop context.CancelFunc
}

func (s *System) AppVersion() string { return Version }

func (s *System) Status(ctx context.Context) core.SystemStatus { return s.c.SystemStatus(ctx) }

func (s *System) Settings() core.Settings { return s.c.Settings() }

func (s *System) SetSetting(key, value string) error { return s.c.SetSetting(key, value) }

func (s *System) PullKamal() error {
	ctx, cancel := context.WithCancel(context.Background())
	s.pullMu.Lock()
	s.pullStop = cancel
	s.pullMu.Unlock()
	defer cancel()
	return s.c.PullKamal(ctx)
}

// MCPStatus reports assistant access for Settings.
func (s *System) MCPStatus() core.MCPStatus { return s.c.MCPStatus() }

// UpdateStatus returns what the last check for a new version found.
func (s *System) UpdateStatus() core.UpdateStatus { return s.c.UpdateStatus() }

// CheckUpdate asks GitHub for the newest release now.
func (s *System) CheckUpdate(ctx context.Context) core.UpdateStatus { return s.c.CheckUpdate(ctx) }

// ApplyUpdate installs the newest release and restarts Hantra.
func (s *System) ApplyUpdate(ctx context.Context) error {
	return s.c.ApplyUpdate(context.WithoutCancel(ctx))
}

// AnswerMCP is the user's answer to an assistant's request.
func (s *System) AnswerMCP(id string, allow bool) { s.c.AnswerMCP(id, allow) }

// OpenDocker launches Docker Desktop or OrbStack on the laptop.
func (s *System) OpenDocker(ctx context.Context) error { return dockerx.Open(ctx) }

// PortalStatus reports the web portal for Settings.
func (s *System) PortalStatus() portal.Status {
	if s.portal == nil {
		return portal.Status{URLs: []string{}, Sessions: []portal.SessionInfo{}}
	}
	return s.portal.Status()
}

// SetPortal turns the web portal on or off and sets who can reach it.
func (s *System) SetPortal(in portal.Input) (portal.Status, error) {
	if s.portal == nil {
		return portal.Status{}, apperr.New(apperr.PortalBlocked)
	}
	return s.portal.Configure(in)
}

// SetPortalPassword sets the password browsers sign in with. Every browser
// is signed out.
func (s *System) SetPortalPassword(password string) error {
	if s.portal == nil {
		return apperr.New(apperr.PortalBlocked)
	}
	return s.portal.SetPassword(password)
}

// PortalSignOutAll signs every browser out.
func (s *System) PortalSignOutAll() {
	if s.portal != nil {
		s.portal.SignOutAll()
	}
}

func (s *System) CancelPull() {
	s.pullMu.Lock()
	if s.pullStop != nil {
		s.pullStop()
	}
	s.pullMu.Unlock()
}

func (s *System) PickFolder(title string) (string, error) {
	return application.Get().Dialog.OpenFile().SetTitle(title).CanChooseDirectories(true).CanChooseFiles(false).
		CanCreateDirectories(false).PromptForSingleSelection()
}

func (s *System) PickFile(title string) (string, error) {
	return application.Get().Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).ShowHiddenFiles(true).PromptForSingleSelection()
}

// LocalKeys lists the private keys in ~/.ssh by name and type, so the
// user can pick one instead of hunting for the file.
func (s *System) LocalKeys() []sshx.LocalKey {
	home, err := os.UserHomeDir()
	if err != nil {
		return []sshx.LocalKey{}
	}
	return sshx.LocalKeys(filepath.Join(home, ".ssh"))
}

// CompleteFolder lists the folders matching a path as it is typed.
func (s *System) CompleteFolder(input string) []folders.Dir { return folders.Complete(input) }

// SuggestFolders lists project folders found in the usual places.
func (s *System) SuggestFolders() []folders.Dir { return folders.Suggest(8) }

// Vault

type Vault struct{ c *core.Core }

func (v *Vault) Status() vault.Status                { return v.c.Vault.Status() }
func (v *Vault) Setup(mode, passphrase string) error { return v.c.Vault.Init(mode, passphrase) }
func (v *Vault) Unlock(passphrase string) error      { return v.c.Vault.Unlock(passphrase) }
func (v *Vault) Lock()                               { v.c.Vault.Lock() }
func (v *Vault) SetPassphrase(current, next string) error {
	return v.c.Vault.SetPassphrase(current, next)
}
func (v *Vault) UseKeychain(current string) error    { return v.c.Vault.UseKeychain(current) }
func (v *Vault) SetAutoLock(minutes int) error       { return v.c.Vault.SetAutoLockMinutes(minutes) }
func (v *Vault) Entries() ([]core.VaultEntry, error) { return v.c.VaultEntries() }
func (v *Vault) Reveal(id string) (string, error)    { return v.c.Vault.Reveal(id) }

// Servers

type Servers struct{ c *core.Core }

func (s *Servers) List() ([]core.ServerView, error)     { return s.c.Servers() }
func (s *Servers) Get(id string) (*store.Server, error) { return s.c.Server(id) }
func (s *Servers) ScanHostKey(ctx context.Context, host string, port int) (*sshx.HostKeyInfo, error) {
	return s.c.ScanHostKey(ctx, host, port)
}
func (s *Servers) Create(ctx context.Context, in core.ServerInput) (*store.Server, error) {
	return s.c.CreateServer(ctx, in)
}
func (s *Servers) InstallKey(ctx context.Context, id, password string) (*store.Server, error) {
	return s.c.InstallKey(ctx, id, password)
}
func (s *Servers) Test(ctx context.Context, id string) (*store.Server, error) {
	return s.c.TestServer(ctx, id)
}
func (s *Servers) Update(id string, up core.ServerUpdate) (*store.Server, error) {
	return s.c.UpdateServer(id, up)
}
func (s *Servers) TrustHostKey(id, hostKey string) (*store.Server, error) {
	return s.c.TrustHostKey(id, hostKey)
}
func (s *Servers) InstallCommand(id string) (string, error) { return s.c.InstallCommand(id) }
func (s *Servers) Delete(ctx context.Context, id string, revoke bool) error {
	return s.c.DeleteServer(ctx, id, revoke)
}
func (s *Servers) Apps(id string) ([]core.ServerApp, error) { return s.c.ServerApps(id) }

// Workloads lists what else runs on the server. It only reads.
func (s *Servers) Workloads(ctx context.Context, id string) ([]sshx.Workload, error) {
	return s.c.ServerWorkloads(ctx, id)
}

// SetProxyPort puts kamal-proxy behind the server's own web server (a
// local port) or in front of everything (0).
func (s *Servers) SetProxyPort(ctx context.Context, id string, port int) (*store.Server, error) {
	return s.c.SetProxyPort(ctx, id, port)
}

// WebServerBlock is the config to add to the server's web server so the
// target's domain reaches its app in shared mode.
func (s *Servers) WebServerBlock(ctx context.Context, targetID, owner string) (*core.WebServerBlock, error) {
	return s.c.WebServerBlock(ctx, targetID, owner)
}

// Projects

type Projects struct{ c *core.Core }

func (p *Projects) List() ([]core.ProjectView, error)        { return p.c.Projects() }
func (p *Projects) Get(id string) (*core.ProjectView, error) { return p.c.Project(id) }
func (p *Projects) InspectFolder(ctx context.Context, path string) (*core.Inspection, error) {
	return p.c.InspectFolder(ctx, path)
}
func (p *Projects) InspectGit(ctx context.Context, url, branch, credID string) (*core.Inspection, error) {
	return p.c.InspectGit(ctx, url, branch, credID)
}
func (p *Projects) GitBranches(ctx context.Context, url, credID string) ([]string, error) {
	return p.c.GitBranches(ctx, url, credID)
}
func (p *Projects) Create(ctx context.Context, in core.ProjectInput) (*core.ProjectView, error) {
	return p.c.CreateProject(ctx, in)
}
func (p *Projects) Update(id string, up core.ProjectUpdate) (*core.ProjectView, error) {
	return p.c.UpdateProject(id, up)
}

// CheckSite opens the app's public address and says why it fails, if it does.
func (p *Projects) CheckSite(ctx context.Context, targetID string) (*core.SiteCheck, error) {
	return p.c.CheckSite(ctx, targetID)
}

// Icon returns the project's favicon as a data: URL, or "".
func (p *Projects) Icon(id string) (string, error)         { return p.c.ProjectIcon(id) }
func (p *Projects) Delete(id string) error                 { return p.c.DeleteProject(id) }
func (p *Projects) Env(targetID string) (*core.Env, error) { return p.c.Env(targetID) }
func (p *Projects) SaveEnv(targetID string, in core.EnvInput) (*core.Env, error) {
	return p.c.SaveEnv(targetID, in)
}
func (p *Projects) RevealSecret(targetID, key string) (string, error) {
	return p.c.RevealSecret(targetID, key)
}
func (p *Projects) ParseDotenv(path string) ([]core.DotenvEntry, error) {
	return p.c.ParseDotenvFile(path)
}

// EnvFiles lists the .env files in a local project's folder.
func (p *Projects) EnvFiles(targetID string) ([]core.EnvFile, error) {
	return p.c.EnvFiles(targetID)
}

// ParseDotenvText reads .env text pasted or uploaded in a browser.
func (p *Projects) ParseDotenvText(text string) ([]core.DotenvEntry, error) {
	return p.c.ParseDotenvText(text)
}
func (p *Projects) PreviewConfig(targetID string) (map[string]string, error) {
	return p.c.PreviewConfig(targetID)
}
func (p *Projects) GitCredentials() ([]*store.GitCredential, error) { return p.c.GitCredentials() }
func (p *Projects) CreateGitToken(in core.GitTokenInput) (*store.GitCredential, error) {
	return p.c.CreateGitToken(in)
}
func (p *Projects) CreateGitKey(in core.GitKeyInput) (*store.GitCredential, error) {
	return p.c.CreateGitKey(in)
}
func (p *Projects) ScanGitHost(ctx context.Context, url string) (*sshx.HostKeyInfo, error) {
	return p.c.ScanGitHost(ctx, url)
}
func (p *Projects) TrustGitHost(host, key string) error { return p.c.TrustGitHost(host, key) }
func (p *Projects) DeleteGitCredential(id string) error { return p.c.DeleteGitCredential(id) }

// Deploys

type Deploys struct{ c *core.Core }

// Readiness checks everything a deploy needs without changing anything.
func (d *Deploys) Readiness(ctx context.Context, targetID string) (*core.Readiness, error) {
	return d.c.Readiness(ctx, targetID)
}

func (d *Deploys) Deploy(ctx context.Context, targetID string, opts core.DeployOptions) (string, error) {
	return d.c.Deploy(ctx, targetID, opts)
}
func (d *Deploys) Rollback(targetID, version string) (string, error) {
	return d.c.Rollback(targetID, version)
}
func (d *Deploys) Operate(targetID, kind string) (string, error)  { return d.c.Operate(targetID, kind) }
func (d *Deploys) Cancel(runID string) error                      { return d.c.CancelRun(runID) }
func (d *Deploys) Active(targetID string) *core.ActiveRun         { return d.c.ActiveRunFor(targetID) }
func (d *Deploys) ActiveRuns() []*store.Run                       { return d.c.ActiveRuns() }
func (d *Deploys) Runs(f store.RunFilter) ([]*store.Run, error)   { return d.c.Runs(f) }
func (d *Deploys) Run(id string) (*store.Run, error)              { return d.c.Run(id) }
func (d *Deploys) RunLog(id string) ([]string, error)             { return d.c.RunLog(id) }
func (d *Deploys) Versions(targetID string) ([]*store.Run, error) { return d.c.Versions(targetID) }
func (d *Deploys) StartAppLogs(targetID string, lines int) error {
	return d.c.StartAppLogs(targetID, lines)
}
func (d *Deploys) StopAppLogs(targetID string) { d.c.StopAppLogs(targetID) }
