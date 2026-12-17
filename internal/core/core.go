// Package core is Hantra's application logic, independent of Wails so it
// can also power the headless mode planned for v0.3.
package core

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hantra/internal/events"
	"hantra/internal/store"
	"hantra/internal/sysx"
	"hantra/internal/vault"
)

const DefaultKamalImage = "ghcr.io/basecamp/kamal:v2.12.0"

type Core struct {
	DB      *store.Store
	Vault   *vault.Vault
	Events  events.Emitter
	DataDir string

	mu      sync.Mutex
	active  map[string]*activeRun // run id
	byTgt   map[string]string     // target id -> run id
	streams map[string]context.CancelFunc
	pending map[string]string // pending git clone id -> dir

	mcp mcpState
	upd updateState
}

type activeRun struct {
	cancel context.CancelFunc
	run    *store.Run
	lines  []string // recent lines for late subscribers
}

func New(dataDir string, kr vault.Keyring, em events.Emitter) (*Core, error) {
	for _, sub := range []string{"", "workspaces", "logs"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o700); err != nil {
			return nil, err
		}
	}
	db, err := store.Open(filepath.Join(dataDir, "hantra.db"))
	if err != nil {
		return nil, err
	}
	if em == nil {
		em = events.Nop{}
	}
	c := &Core{
		DB: db, Vault: vault.New(db, kr), Events: em, DataDir: dataDir,
		active: map[string]*activeRun{}, byTgt: map[string]string{}, streams: map[string]context.CancelFunc{},
		pending: map[string]string{},
	}
	_ = db.MarkInterruptedRuns(sysx.NowMs())
	c.Vault.OnLocked(func() { c.Events.Emit(events.VaultLocked, nil) })
	_ = c.Vault.Open() // keychain mode opens silently; failures surface in Status
	return c, nil
}

// Watch runs background housekeeping until ctx ends.
func (c *Core) Watch(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.mu.Lock()
			busy := len(c.active) > 0 || len(c.streams) > 0
			c.mu.Unlock()
			if busy {
				c.Vault.Touch()
			}
			c.Vault.CheckIdle()
		}
	}
}

func (c *Core) Close() {
	c.mcp.mu.Lock()
	c.stopMCPLocked()
	c.mcp.mu.Unlock()
	c.mu.Lock()
	for _, r := range c.active {
		r.cancel()
	}
	for _, s := range c.streams {
		s()
	}
	c.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	_ = c.DB.Close()
}

func (c *Core) KamalImage() string {
	if v, _ := c.DB.Setting("kamal_image"); v != "" {
		return v
	}
	return DefaultKamalImage
}

func (c *Core) workspace(projectID string) string {
	return filepath.Join(c.DataDir, "workspaces", projectID)
}

func (c *Core) logPath(runID string) string {
	return filepath.Join(c.DataDir, "logs", runID+".log")
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// serverBusy reports whether any run is active on a target of the server.
func (c *Core) serverBusy(serverID string) bool {
	ts, err := c.DB.TargetsForServer(serverID)
	if err != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range ts {
		if _, ok := c.byTgt[t.ID]; ok {
			return true
		}
	}
	return false
}
