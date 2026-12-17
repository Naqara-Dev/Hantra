// Package events decouples the core from Wails. The app layer plugs in
// an Emitter that forwards to the webview.
package events

const (
	DeployLog      = "deploy:log"
	DeployStage    = "deploy:stage"
	DeployFinished = "deploy:finished"
	AppLog         = "app:log"
	AppLogEnded    = "app:log-ended"
	PullProgress   = "kamal:pull"
	VaultLocked    = "vault:locked"
	// New versions of Hantra.
	UpdateAvailable = "update:available"
	UpdateProgress  = "update:progress"
	// Assistant (MCP) access.
	MCPApproval     = "mcp:approval"
	MCPApprovalGone = "mcp:approval-gone"
	MCPStarted      = "mcp:started"
)

type Emitter interface {
	Emit(name string, data any)
}

type Nop struct{}

func (Nop) Emit(string, any) {}

// Func adapts a function to Emitter.
type Func func(name string, data any)

func (f Func) Emit(name string, data any) { f(name, data) }
