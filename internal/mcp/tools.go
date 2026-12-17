package mcp

import "context"

type tool struct {
	name, title, desc string
	props             map[string]any
	required          []string
	write             bool // needs the deploy level
	destructive       bool
	run               func(ctx context.Context, s *Session, args map[string]any) (any, error)
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

var projectArg = map[string]any{"project": prop("string", "Project name or id")}

var tools = []*tool{
	{name: "list_projects", title: "List projects", desc: "All projects with their server, address, live version and last run.",
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) { return s.api.Projects() }},
	{name: "get_project", title: "Get project", desc: "One project: source, server, domain, live version, env variable names (never values) and last run.",
		props: projectArg, required: []string{"project"},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			return s.api.Project(str(a, "project"))
		}},
	{name: "list_servers", title: "List servers", desc: "All servers with address, OS, Docker version, free disk and apps.",
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) { return s.api.Servers() }},
	{name: "check_server", title: "Check server", desc: "Connect to a server over SSH with its pinned key and refresh OS, Docker and disk facts. Changes nothing on the server.",
		props: map[string]any{"server": prop("string", "Server name or id")}, required: []string{"server"},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			return s.api.TestServer(ctx, str(a, "server"))
		}},
	{name: "check_ready", title: "Check deploy readiness", desc: "Check everything a deploy of the project needs, on this computer and on the server, without changing anything. Each failed check names what to fix.",
		props: projectArg, required: []string{"project"},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			return s.api.Readiness(ctx, str(a, "project"))
		}},
	{name: "list_runs", title: "List runs", desc: "Recent deploys, rollbacks and other runs, newest first.",
		props: map[string]any{"project": prop("string", "Project name or id; empty for all projects"), "limit": prop("integer", "How many, 1 to 100 (default 20)")},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			return s.api.Runs(str(a, "project"), num(a, "limit", 20, 100))
		}},
	{name: "get_run", title: "Get run", desc: "Status, stages and error of one run. Poll this after deploy until status is not running.",
		props: map[string]any{"run_id": prop("string", "Run id")}, required: []string{"run_id"},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			return s.api.Run(str(a, "run_id"))
		}},
	{name: "get_run_log", title: "Get run log", desc: "The last lines of a run's log. Secrets are already masked.",
		props: map[string]any{"run_id": prop("string", "Run id"), "tail": prop("integer", "Lines from the end, 1 to 1000 (default 200)")}, required: []string{"run_id"},
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			lines, err := s.api.RunLog(str(a, "run_id"), num(a, "tail", 200, 1000))
			if err != nil {
				return nil, err
			}
			return map[string]any{"lines": lines}, nil
		}},
	{name: "deploy", title: "Deploy project", desc: "Build the project on this computer and ship it to its server. The user may be asked to approve it in Hantra. Returns the run id.",
		props: projectArg, required: []string{"project"}, write: true,
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			p := str(a, "project")
			if err := s.api.Approve(ctx, s.client, "deploy", p, ""); err != nil {
				return nil, err
			}
			return s.api.Deploy(ctx, p)
		}},
	{name: "rollback", title: "Roll back project", desc: "Switch the project back to an earlier version that is still on the server. The user may be asked to approve it in Hantra.",
		props: map[string]any{"project": prop("string", "Project name or id"), "version": prop("string", "Version from list_runs")}, required: []string{"project", "version"}, write: true, destructive: true,
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			p, v := str(a, "project"), str(a, "version")
			if err := s.api.Approve(ctx, s.client, "rollback", p, v); err != nil {
				return nil, err
			}
			return s.api.Rollback(ctx, p, v)
		}},
	{name: "restart", title: "Restart project", desc: "Restart the project's running containers without building. The user may be asked to approve it in Hantra.",
		props: projectArg, required: []string{"project"}, write: true,
		run: func(ctx context.Context, s *Session, a map[string]any) (any, error) {
			p := str(a, "project")
			if err := s.api.Approve(ctx, s.client, "restart", p, ""); err != nil {
				return nil, err
			}
			return s.api.Restart(ctx, p)
		}},
}

func findTool(name string) *tool {
	for _, t := range tools {
		if t.name == name {
			return t
		}
	}
	return nil
}

// toolList only offers write tools when the user allowed them, so an
// assistant with read access does not try them.
func (s *Session) toolList() []map[string]any {
	level := s.api.Level()
	out := []map[string]any{}
	for _, t := range tools {
		if level == LevelOff || (t.write && level != LevelDeploy) {
			continue
		}
		props := t.props
		if props == nil {
			props = map[string]any{}
		}
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(t.required) > 0 {
			schema["required"] = t.required
		}
		out = append(out, map[string]any{
			"name": t.name, "title": t.title, "description": t.desc, "inputSchema": schema,
			"annotations": map[string]any{
				"title": t.title, "readOnlyHint": !t.write, "destructiveHint": t.destructive,
				"idempotentHint": !t.write, "openWorldHint": t.write,
			},
		})
	}
	return out
}
