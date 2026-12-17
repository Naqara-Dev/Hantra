package core

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/events"
	"hantra/internal/mcp"
	"hantra/internal/store"
	"hantra/internal/sysx"
)

// Assistant (MCP) access. Off by default; the user picks read or deploy in
// Settings, and by default every deploy, rollback and restart asked for by
// an assistant waits for a click in the app.

const approvalTimeout = 2 * time.Minute

type mcpState struct {
	mu       sync.Mutex
	version  string
	listener net.Listener
	cancel   context.CancelFunc
	waiting  map[string]chan bool
}

// MCPApproval is sent to the UI when an assistant wants to change something.
type MCPApproval struct {
	ID      string `json:"id"`
	Client  string `json:"client"`
	Action  string `json:"action"`
	Project string `json:"project"`
	Detail  string `json:"detail"`
}

// MCPStarted tells the UI a run was started by an assistant.
type MCPStarted struct {
	RunID   string `json:"runId"`
	Client  string `json:"client"`
	Action  string `json:"action"`
	Project string `json:"project"`
}

func (c *Core) mcpLevel() string {
	all, _ := c.DB.Settings()
	switch v := all["mcp_level"]; v {
	case mcp.LevelRead, mcp.LevelDeploy:
		return v
	}
	return mcp.LevelOff
}

func (c *Core) mcpConfirm() bool {
	all, _ := c.DB.Settings()
	return all["mcp_confirm"] != "0"
}

// MCPStatus is shown in Settings.
type MCPStatus struct {
	Level     string `json:"level"`
	Confirm   bool   `json:"confirm"`
	Listening bool   `json:"listening"`
	Command   string `json:"command"`
}

func (c *Core) MCPStatus() MCPStatus {
	c.mcp.mu.Lock()
	listening := c.mcp.listener != nil
	c.mcp.mu.Unlock()
	exe, _ := os.Executable()
	return MCPStatus{Level: c.mcpLevel(), Confirm: c.mcpConfirm(), Listening: listening, Command: exe}
}

// SyncMCP starts or stops the socket to match the setting. version is the
// app version shown to clients; it is remembered for later calls.
func (c *Core) SyncMCP(version string) error {
	c.mcp.mu.Lock()
	defer c.mcp.mu.Unlock()
	if version != "" {
		c.mcp.version = version
	}
	on := c.mcpLevel() != mcp.LevelOff
	switch {
	case on && c.mcp.listener == nil:
		l, err := mcp.Listen(c.DataDir)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.mcp.listener, c.mcp.cancel = l, cancel
		go mcp.Accept(ctx, l, &mcpAPI{c: c}, c.mcp.version)
	case !on && c.mcp.listener != nil:
		c.stopMCPLocked()
	}
	return nil
}

func (c *Core) stopMCPLocked() {
	if c.mcp.listener == nil {
		return
	}
	c.mcp.cancel()
	_ = c.mcp.listener.Close()
	_ = os.Remove(filepath.Join(c.DataDir, mcp.SocketName))
	c.mcp.listener, c.mcp.cancel = nil, nil
	for id, ch := range c.mcp.waiting {
		close(ch)
		delete(c.mcp.waiting, id)
	}
}

// AnswerMCP is the user's click on an approval dialog.
func (c *Core) AnswerMCP(id string, allow bool) {
	c.mcp.mu.Lock()
	ch := c.mcp.waiting[id]
	delete(c.mcp.waiting, id)
	c.mcp.mu.Unlock()
	if ch != nil {
		ch <- allow
		close(ch)
	}
}

// mcpAPI adapts Core to the tools. It returns plain maps with only what an
// assistant needs: names, states, versions. Never keys or secret values.
type mcpAPI struct{ c *Core }

func (a *mcpAPI) Level() string { return a.c.mcpLevel() }

func (a *mcpAPI) project(ref string) (*ProjectView, error) {
	list, err := a.c.Projects()
	if err != nil {
		return nil, err
	}
	var hits []ProjectView
	for _, p := range list {
		if p.ID == ref {
			return &p, nil
		}
		if strings.EqualFold(p.Name, ref) {
			hits = append(hits, p)
		}
	}
	switch len(hits) {
	case 1:
		return &hits[0], nil
	case 0:
		return nil, apperr.New(apperr.NotFound, "what", "project", "name", ref)
	}
	return nil, apperr.New(apperr.Invalid, "field", "project", "reason", "duplicate", "hint", "use the project id")
}

func (a *mcpAPI) target(ref string) (*ProjectView, error) {
	p, err := a.project(ref)
	if err != nil {
		return nil, err
	}
	if p.Target == nil || p.Target.ServerID == "" {
		return nil, apperr.New(apperr.ServerNotReady, "project", p.Name)
	}
	return p, nil
}

func runInfo(r *store.Run) map[string]any {
	if r == nil {
		return nil
	}
	stages := []map[string]any{}
	for _, s := range r.Stages {
		stages = append(stages, map[string]any{"stage": s.Key, "status": s.Status})
	}
	m := map[string]any{
		"id": r.ID, "kind": r.Kind, "status": r.Status, "version": r.Version, "commit": r.CommitInfo,
		"project": r.ProjectName, "server": r.ServerName, "stages": stages,
		"startedAt": time.UnixMilli(r.StartedAt).Format(time.RFC3339),
	}
	if r.FinishedAt > 0 {
		m["finishedAt"] = time.UnixMilli(r.FinishedAt).Format(time.RFC3339)
		m["seconds"] = (r.FinishedAt - r.StartedAt) / 1000
	}
	if r.ErrorCode != "" {
		m["error"] = map[string]any{"code": r.ErrorCode, "params": r.ErrorParams}
	}
	return m
}

func projectInfo(p *ProjectView, full bool) map[string]any {
	m := map[string]any{"id": p.ID, "name": p.Name, "framework": p.Framework, "source": p.SourceType, "url": p.URL, "server": p.ServerName}
	if p.LastRun != nil {
		m["lastRun"] = map[string]any{"id": p.LastRun.ID, "kind": p.LastRun.Kind, "status": p.LastRun.Status, "version": p.LastRun.Version}
	}
	if t := p.Target; t != nil {
		m["liveVersion"] = t.CurrentVersion
		m["deployed"] = t.SetupDone
		if full {
			m["domain"] = t.Domain
			m["https"] = t.SSL
			m["serviceName"] = t.ServiceName
			names := []string{}
			for k := range t.EnvClear {
				names = append(names, k)
			}
			slices.Sort(names)
			secrets := slices.Clone(t.SecretKeys)
			slices.Sort(secrets)
			m["envNames"] = names
			m["secretNames"] = secrets
		}
	}
	if full {
		m["appPort"] = p.AppPort
		m["healthcheckPath"] = p.HealthcheckPath
		if p.SourceType == "image" {
			m["image"] = p.Image
		} else if p.SourceType == "git" {
			m["gitUrl"] = p.GitURL
			m["branch"] = p.GitBranch
		} else {
			m["folder"] = p.LocalPath
		}
	}
	return m
}

func (a *mcpAPI) Projects() (any, error) {
	list, err := a.c.Projects()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for i := range list {
		out = append(out, projectInfo(&list[i], false))
	}
	return map[string]any{"projects": out}, nil
}

func (a *mcpAPI) Project(ref string) (any, error) {
	p, err := a.project(ref)
	if err != nil {
		return nil, err
	}
	return projectInfo(p, true), nil
}

func serverInfo(s *store.Server) map[string]any {
	return map[string]any{
		"id": s.ID, "name": s.Name, "host": s.Host, "port": s.Port, "user": s.User, "ready": s.KeyInstalled,
		"os": s.OS, "arch": s.Arch, "docker": s.DockerVersion, "ramMb": s.RAMMB, "diskFreeMb": s.DiskFreeMB, "diskTotalMb": s.DiskTotalMB,
	}
}

func (a *mcpAPI) Servers() (any, error) {
	list, err := a.c.Servers()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, s := range list {
		m := serverInfo(s.Server)
		m["apps"] = s.AppCount
		out = append(out, m)
	}
	return map[string]any{"servers": out}, nil
}

func (a *mcpAPI) TestServer(ctx context.Context, ref string) (any, error) {
	list, err := a.c.Servers()
	if err != nil {
		return nil, err
	}
	id := ""
	for _, s := range list {
		if s.ID == ref || strings.EqualFold(s.Name, ref) || s.Host == ref {
			if id != "" && s.ID != id {
				return nil, apperr.New(apperr.Invalid, "field", "server", "reason", "duplicate", "hint", "use the server id")
			}
			id = s.ID
		}
	}
	if id == "" {
		return nil, apperr.New(apperr.NotFound, "what", "server", "name", ref)
	}
	s, err := a.c.TestServer(ctx, id)
	if err != nil {
		return nil, err
	}
	return serverInfo(s), nil
}

func (a *mcpAPI) Readiness(ctx context.Context, ref string) (any, error) {
	p, err := a.project(ref)
	if err != nil {
		return nil, err
	}
	if p.Target == nil {
		return nil, apperr.New(apperr.ServerNotReady, "project", p.Name)
	}
	return a.c.Readiness(ctx, p.Target.ID)
}

func (a *mcpAPI) Runs(ref string, limit int) (any, error) {
	f := store.RunFilter{Limit: limit}
	if ref != "" {
		p, err := a.project(ref)
		if err != nil {
			return nil, err
		}
		f.ProjectID = p.ID
	}
	rs, err := a.c.Runs(f)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, r := range rs {
		out = append(out, runInfo(r))
	}
	return map[string]any{"runs": out}, nil
}

func (a *mcpAPI) Run(id string) (any, error) {
	r, err := a.c.Run(id)
	if err != nil {
		return nil, err
	}
	return runInfo(r), nil
}

func (a *mcpAPI) RunLog(id string, tail int) ([]string, error) {
	lines, err := a.c.RunLog(id)
	if err != nil {
		return nil, err
	}
	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	return lines, nil
}

func (a *mcpAPI) Approve(ctx context.Context, client, action, ref, detail string) error {
	p, err := a.project(ref)
	if err != nil {
		return err
	}
	if !a.c.mcpConfirm() {
		return nil
	}
	if client == "" {
		client = "AI assistant"
	}
	ch := make(chan bool, 1)
	id := sysx.NewID()
	a.c.mcp.mu.Lock()
	if a.c.mcp.waiting == nil {
		a.c.mcp.waiting = map[string]chan bool{}
	}
	a.c.mcp.waiting[id] = ch
	a.c.mcp.mu.Unlock()
	a.c.Events.Emit(events.MCPApproval, MCPApproval{ID: id, Client: client, Action: action, Project: p.Name, Detail: detail})

	timer := time.NewTimer(approvalTimeout)
	defer timer.Stop()
	select {
	case ok := <-ch:
		if ok {
			return nil
		}
		return mcp.ErrDenied
	case <-timer.C:
	case <-ctx.Done():
	}
	a.c.mcp.mu.Lock()
	delete(a.c.mcp.waiting, id)
	a.c.mcp.mu.Unlock()
	a.c.Events.Emit(events.MCPApprovalGone, id)
	return errors.New("no answer in Hantra within 2 minutes; the action was not started")
}

func (a *mcpAPI) started(runID, action, project string) map[string]any {
	a.c.Events.Emit(events.MCPStarted, MCPStarted{RunID: runID, Action: action, Project: project})
	return map[string]any{"runId": runID, "status": "running", "next": "Poll get_run with this id until status is not running."}
}

func (a *mcpAPI) Deploy(ctx context.Context, ref string) (any, error) {
	p, err := a.target(ref)
	if err != nil {
		return nil, err
	}
	id, err := a.c.Deploy(ctx, p.Target.ID, DeployOptions{})
	if err != nil {
		return nil, err
	}
	return a.started(id, "deploy", p.Name), nil
}

func (a *mcpAPI) Rollback(ctx context.Context, ref, version string) (any, error) {
	p, err := a.target(ref)
	if err != nil {
		return nil, err
	}
	id, err := a.c.Rollback(p.Target.ID, version)
	if err != nil {
		return nil, err
	}
	return a.started(id, "rollback", p.Name), nil
}

func (a *mcpAPI) Restart(ctx context.Context, ref string) (any, error) {
	p, err := a.target(ref)
	if err != nil {
		return nil, err
	}
	id, err := a.c.Operate(p.Target.ID, "restart")
	if err != nil {
		return nil, err
	}
	return a.started(id, "restart", p.Name), nil
}
