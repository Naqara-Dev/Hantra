// Package mcp lets AI assistants (Claude Code, Cursor and others) look at
// and operate Hantra through the Model Context Protocol.
//
// The server runs inside the Hantra app and listens on a unix socket in the
// data folder; `hantra mcp` is a small stdio bridge that clients launch.
// It speaks both the stateless 2026-07-28 protocol (server/discover and
// per-request _meta) and the older initialize handshake.
//
// It never exposes secret values, SSH keys or git tokens: the API it is
// given only returns names, states and redacted logs.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"hantra/internal/apperr"
)

const (
	modern = "2026-07-28"
	// Name and version shown to clients.
	serverName = "hantra"
)

var (
	modernVersions = []string{modern}
	legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}
)

// Access levels, chosen by the user in Settings.
const (
	LevelOff    = "off"
	LevelRead   = "read"
	LevelDeploy = "deploy"
)

// API is what the tools may do. core implements it; tests use a fake.
type API interface {
	Level() string
	Projects() (any, error)
	Project(ref string) (any, error)
	Servers() (any, error)
	TestServer(ctx context.Context, ref string) (any, error)
	Readiness(ctx context.Context, project string) (any, error)
	Runs(project string, limit int) (any, error)
	Run(id string) (any, error)
	RunLog(id string, tail int) ([]string, error)
	// Approve asks the person at the computer. It blocks until they answer
	// and returns an error when they decline or do not answer in time.
	Approve(ctx context.Context, client, action, project, detail string) error
	Deploy(ctx context.Context, project string) (any, error)
	Rollback(ctx context.Context, project, version string) (any, error)
	Restart(ctx context.Context, project string) (any, error)
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type meta struct {
	Version    string `json:"io.modelcontextprotocol/protocolVersion"`
	ClientInfo *struct {
		Name string `json:"name"`
	} `json:"io.modelcontextprotocol/clientInfo"`
}

// Session is one client connection.
type Session struct {
	api     API
	version string
	legacy  bool
	client  string
}

func NewSession(api API, version string) *Session {
	return &Session{api: api, version: version}
}

// Serve reads newline delimited JSON-RPC from r and writes replies to w.
// Requests run concurrently so a slow deploy approval does not block pings.
func (s *Session) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	var mu sync.Mutex
	var wg sync.WaitGroup
	defer wg.Wait()
	write := func(b []byte) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write(append(b, '\n'))
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := slices.Clone(sc.Bytes())
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		// initialize must finish before later requests read the session.
		if strings.Contains(string(line), `"initialize"`) {
			if out := s.Handle(ctx, line); out != nil {
				write(out)
			}
			continue
		}
		wg.Go(func() {
			if out := s.Handle(ctx, line); out != nil {
				write(out)
			}
		})
	}
	return sc.Err()
}

// Handle processes one message and returns the reply, or nil for
// notifications.
func (s *Session) Handle(ctx context.Context, line []byte) []byte {
	var req request
	if err := json.Unmarshal(line, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		return encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "Parse error"}})
	}
	isNotification := len(req.ID) == 0
	result, rerr := s.dispatch(ctx, &req)
	if isNotification {
		return nil
	}
	resp := response{JSONRPC: "2.0", ID: req.ID}
	if rerr != nil {
		resp.Error = rerr
	} else {
		resp.Result = result
	}
	return encode(resp)
}

func encode(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (s *Session) dispatch(ctx context.Context, req *request) (any, *rpcError) {
	var params struct {
		Meta            *meta                  `json:"_meta"`
		ProtocolVersion string                 `json:"protocolVersion"`
		ClientInfo      *struct{ Name string } `json:"clientInfo"`
		Name            string                 `json:"name"`
		Arguments       json.RawMessage        `json:"arguments"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, &rpcError{Code: -32602, Message: "Invalid params"}
		}
	}

	switch req.Method {
	case "initialize":
		s.legacy = true
		if params.ClientInfo != nil {
			s.client = params.ClientInfo.Name
		}
		v := legacyVersions[0]
		if slices.Contains(legacyVersions, params.ProtocolVersion) {
			v = params.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": serverName, "title": "Hantra", "version": s.version},
			"instructions":    instructions,
		}, nil
	case "notifications/initialized", "notifications/cancelled":
		return nil, nil
	case "ping":
		return map[string]any{}, nil
	}

	// Modern requests carry the version on every call.
	if !s.legacy {
		if params.Meta == nil || params.Meta.Version == "" {
			return nil, &rpcError{Code: -32602, Message: "Invalid params: missing io.modelcontextprotocol/protocolVersion"}
		}
		if !slices.Contains(modernVersions, params.Meta.Version) {
			return nil, &rpcError{Code: -32022, Message: "Unsupported protocol version",
				Data: map[string]any{"supported": append(slices.Clone(modernVersions), legacyVersions...), "requested": params.Meta.Version}}
		}
		if params.Meta.ClientInfo != nil {
			s.client = params.Meta.ClientInfo.Name
		}
	}

	switch req.Method {
	case "server/discover":
		return map[string]any{
			"resultType":        "complete",
			"supportedVersions": append(slices.Clone(modernVersions), legacyVersions...),
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"instructions":      instructions,
			"_meta":             map[string]any{"io.modelcontextprotocol/serverInfo": map[string]any{"name": serverName, "title": "Hantra", "version": s.version}},
		}, nil
	case "tools/list":
		return map[string]any{"resultType": "complete", "tools": s.toolList()}, nil
	case "tools/call":
		return s.call(ctx, params.Name, params.Arguments), nil
	}
	return nil, &rpcError{Code: -32601, Message: "Method not found"}
}

const instructions = "Hantra deploys web apps from this computer to the user's own servers with Kamal. " +
	"Refer to projects and servers by name or id. Call check_ready before deploy; it lists what blocks a deploy and how to fix it. " +
	"deploy, rollback and restart start a run and return its id; poll get_run until status is not running, and read get_run_log when it failed. " +
	"Secret values are never available through this server."

// toolResult builds a tools/call result. Data is returned both as JSON text
// and as structuredContent.
func toolResult(data any, isErr bool) map[string]any {
	b, _ := json.MarshalIndent(data, "", "  ")
	out := map[string]any{
		"resultType": "complete",
		"content":    []map[string]any{{"type": "text", "text": string(b)}},
		"isError":    isErr,
	}
	if m, ok := data.(map[string]any); ok {
		out["structuredContent"] = m
	} else if !isErr {
		out["structuredContent"] = map[string]any{"result": data}
	}
	return out
}

func textError(msg string) map[string]any {
	return map[string]any{
		"resultType": "complete",
		"content":    []map[string]any{{"type": "text", "text": msg}},
		"isError":    true,
	}
}

// ErrDenied is returned by Approve when the user says no.
var ErrDenied = errors.New("the user declined this action in Hantra")

func (s *Session) call(ctx context.Context, name string, raw json.RawMessage) map[string]any {
	t := findTool(name)
	if t == nil {
		return textError(fmt.Sprintf("Unknown tool %q.", name))
	}
	level := s.api.Level()
	switch {
	case level == LevelOff:
		return textError("Hantra's assistant access is turned off. The user can turn it on in Hantra under Settings, AI assistant access.")
	case t.write && level != LevelDeploy:
		return textError("Hantra only allows read access. The user can allow deploys in Hantra under Settings, AI assistant access.")
	}
	args := map[string]any{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &args); err != nil {
			return textError("Arguments must be a JSON object.")
		}
	}
	for _, req := range t.required {
		if v, ok := args[req].(string); !ok || strings.TrimSpace(v) == "" {
			return textError(fmt.Sprintf("Missing required argument %q.", req))
		}
	}
	data, err := t.run(ctx, s, args)
	if err != nil {
		return toolResult(map[string]any{"error": errorText(err)}, true)
	}
	return toolResult(data, false)
}

// errorText keeps the stable error code (for example DOCKER_NOT_RUNNING)
// so the assistant can explain it; core errors print as CODE plus params.
func errorText(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		keys := make([]string, 0, len(ae.Params))
		for k := range ae.Params {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := []string{}
		for _, k := range keys {
			parts = append(parts, k+"="+ae.Params[k])
		}
		out := string(ae.Code)
		if len(parts) > 0 {
			out += " (" + strings.Join(parts, ", ") + ")"
		}
		if hint := codeHints[ae.Code]; hint != "" {
			out += ": " + hint
		}
		return out
	}
	return err.Error()
}

// Short English explanations so the assistant can tell the user what to do.
var codeHints = map[apperr.Code]string{
	apperr.VaultLocked:         "the Hantra vault is locked; ask the user to unlock it in the app",
	apperr.DockerNotRunning:    "Docker is not running on the user's computer; ask them to open Docker Desktop or OrbStack",
	apperr.DockerNotInstalled:  "Docker is not installed on the user's computer",
	apperr.ServerNotReady:      "the project has no ready server; set one up in Hantra first",
	apperr.Busy:                "another run for this project is in progress; wait for it",
	apperr.DNSNotPointed:       "the domain does not point at the server yet; the user must add an A record or deploy from the app and skip the check",
	apperr.ConfigEdited:        "Hantra's config files were edited by hand; the user must decide in the app whether to overwrite them",
	apperr.ConfigForeign:       "the folder already has a Kamal config not made by Hantra; the user must decide in the app",
	apperr.FolderMissing:       "the project folder is missing on this computer",
	apperr.NotFound:            "check the name or id with list_projects, list_servers or list_runs",
	apperr.HostKeyChanged:      "the server's identity changed; the user must review this in the app before anything else",
	apperr.RemoteDockerMissing: "Docker is missing on the server; run check_ready for the exact fix",
	apperr.RemoteDockerDenied:  "the server user may not use Docker; the user must add it to the docker group on the server",
	apperr.ServiceTaken:        "another app on the server already uses this service name; the user must decide in the app whether to replace it",
	apperr.RegistryPortTaken:   "a local Kamal registry already runs on another port; the user must resolve it in the app",
	apperr.RegistryPortBusy:    "another program on the user's computer holds the registry port; the user must close it",
	apperr.VersionGone:         "that version was cleaned up on the server; pick a newer one from list_runs",
	apperr.AppNotRunning:       "the app has no running container; deploy or restart it first",
}

func str(args map[string]any, k string) string {
	v, _ := args[k].(string)
	return strings.TrimSpace(v)
}

func num(args map[string]any, k string, def, max int) int {
	f, ok := args[k].(float64)
	if !ok || f < 1 {
		return def
	}
	return min(int(f), max)
}
