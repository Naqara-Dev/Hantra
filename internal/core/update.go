package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/events"
	"hantra/internal/sysx"
	"hantra/internal/update"
)

// UpdateStatus is what the app shows about new versions.
type UpdateStatus struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
	CheckedAt int64  `json:"checkedAt"`
	Auto      bool   `json:"auto"`    // check by itself
	Skipped   string `json:"skipped"` // a version the user chose to skip
	// CanApply is false where the app can't replace itself (.deb, .rpm,
	// a development build); Command then says how to update.
	CanApply  bool   `json:"canApply"`
	Command   string `json:"command"`
	ErrorCode string `json:"errorCode"`
}

type updateState struct {
	mu       sync.Mutex
	version  string
	headless bool
	latest   *update.Release
	checked  int64
	errCode  string
	applying bool
	// Quit closes the app after an update is in place. Set by main.
	quit func()
}

// UpdateProgress is sent while an update downloads and installs.
type UpdateProgress struct {
	Phase string `json:"phase"` // download, install, restart
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// SetupUpdates tells Core which build it runs in. quit is called once a
// new version is in place, after its start has been arranged.
func (c *Core) SetupUpdates(version string, headless bool, quit func()) {
	c.upd.mu.Lock()
	c.upd.version, c.upd.headless, c.upd.quit = version, headless, quit
	c.upd.mu.Unlock()
}

func (c *Core) autoUpdate() bool {
	v, _ := c.DB.Setting("update_check")
	return v != "0"
}

func (c *Core) userAgent() string {
	return "Hantra/" + c.upd.version
}

// UpdateStatus returns the result of the last check without asking GitHub.
func (c *Core) UpdateStatus() UpdateStatus {
	skipped, _ := c.DB.Setting("update_skip")
	c.upd.mu.Lock()
	defer c.upd.mu.Unlock()
	plan := update.PlanFor(c.upd.headless)
	st := UpdateStatus{Current: c.upd.version, CheckedAt: c.upd.checked, Auto: c.autoUpdate(), Skipped: skipped,
		ErrorCode: c.upd.errCode, CanApply: plan.Method != update.Manual && !strings.HasSuffix(c.upd.version, "-dev")}
	if !st.CanApply {
		st.Command = update.InstallCommand
	}
	if plan.Method == update.Binary {
		st.Command = "hantra update"
	}
	if r := c.upd.latest; r != nil {
		st.Latest, st.URL, st.Notes = r.Version, r.URL, r.Notes
		st.Available = update.Newer(c.upd.version, r.Version)
	}
	return st
}

// CheckUpdate asks GitHub for the newest release.
func (c *Core) CheckUpdate(ctx context.Context) UpdateStatus {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rel, err := update.Latest(ctx, c.userAgent())
	c.upd.mu.Lock()
	c.upd.checked = sysx.NowMs()
	c.upd.errCode = ""
	switch {
	case err == nil:
		c.upd.latest = rel
	case errors.Is(err, update.ErrNoRelease):
		c.upd.latest = nil
	default:
		c.upd.errCode = string(apperr.UpdateCheckFailed)
	}
	c.upd.mu.Unlock()
	return c.UpdateStatus()
}

// WatchUpdates checks shortly after start and then twice a day, unless the
// user turned it off. It tells the app once per new version.
func (c *Core) WatchUpdates(ctx context.Context) {
	if strings.HasSuffix(c.upd.version, "-dev") {
		return // development builds are updated by hand
	}
	told := ""
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if c.autoUpdate() {
			st := c.CheckUpdate(ctx)
			if st.Available && st.Latest != st.Skipped && st.Latest != told {
				told = st.Latest
				c.Events.Emit(events.UpdateAvailable, st)
			}
		}
		timer.Reset(12 * time.Hour)
	}
}

// ApplyUpdate downloads the newest release, checks it, puts it in place
// and restarts Hantra. It refuses while a deploy runs.
func (c *Core) ApplyUpdate(ctx context.Context) error {
	st := c.UpdateStatus()
	if !st.Available {
		return apperr.New(apperr.UpdateNone)
	}
	if !st.CanApply {
		return apperr.New(apperr.UpdateManual, "command", st.Command)
	}
	c.mu.Lock()
	busy := len(c.active) > 0
	c.mu.Unlock()
	if busy {
		return apperr.New(apperr.UpdateBusy)
	}
	c.upd.mu.Lock()
	if c.upd.applying {
		c.upd.mu.Unlock()
		return apperr.New(apperr.Busy)
	}
	c.upd.applying = true
	rel, quit, headless := c.upd.latest, c.upd.quit, c.upd.headless
	c.upd.mu.Unlock()
	defer func() {
		c.upd.mu.Lock()
		c.upd.applying = false
		c.upd.mu.Unlock()
	}()

	plan := update.PlanFor(headless)
	dir, err := os.MkdirTemp(filepath.Join(c.DataDir, "workspaces"), "update-")
	if err != nil {
		return err
	}
	// The Windows setup runs after we quit, so its folder stays.
	if plan.Method != update.Installer {
		defer os.RemoveAll(dir)
	}
	file, err := update.Fetch(ctx, rel, plan.Asset, dir, c.userAgent(), func(done, total int64) {
		c.Events.Emit(events.UpdateProgress, UpdateProgress{Phase: "download", Done: done, Total: total})
	})
	if errors.Is(err, update.ErrChecksum) {
		return apperr.New(apperr.UpdateChecksum)
	}
	if err != nil {
		return apperr.Wrap(apperr.UpdateDownloadFailed, err)
	}
	c.Events.Emit(events.UpdateProgress, UpdateProgress{Phase: "install"})
	start, err := update.Apply(ctx, plan, file)
	if errors.Is(err, update.ErrPermission) {
		return apperr.New(apperr.UpdateNoPermission, "path", plan.Target)
	}
	if err != nil {
		return apperr.Wrap(apperr.UpdateInstallFailed, err)
	}
	if start == nil || quit == nil {
		return nil // the headless binary: the caller restarts it
	}
	c.Events.Emit(events.UpdateProgress, UpdateProgress{Phase: "restart"})
	if err := start(); err != nil {
		return apperr.Wrap(apperr.UpdateInstallFailed, err)
	}
	go func() {
		time.Sleep(400 * time.Millisecond) // let the reply reach the window
		quit()
	}()
	return nil
}
