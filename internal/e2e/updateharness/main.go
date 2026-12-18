//go:build e2e

// updateharness runs the same path as "Update and restart" in the app,
// against the real GitHub release, from an old version number:
//
//	go build -tags e2e -o <somewhere>/Hantra.app/Contents/MacOS/Hantra ./internal/e2e/updateharness
//
// The first run writes "started" to update-marker.txt next to the
// executable and updates. If the new copy is this harness again (the
// Windows setup relaunches the same path), it writes "relaunched".
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/vault"
)

func main() {
	exe, _ := os.Executable()
	marker := filepath.Join(filepath.Dir(exe), "update-marker.txt")
	if _, err := os.Stat(marker); err == nil {
		_ = os.WriteFile(marker, []byte("relaunched"), 0o644)
		return
	}
	_ = os.WriteFile(marker, []byte("started"), 0o644)

	dir, err := os.MkdirTemp("", "hantra-harness-")
	if err != nil {
		fail(err)
	}
	c, err := core.New(dir, vault.NewMemKeyring(), events.Func(func(name string, data any) {
		if p, ok := data.(core.UpdateProgress); ok && p.Phase != "download" {
			fmt.Println("phase:", p.Phase)
		}
	}))
	if err != nil {
		fail(err)
	}
	done := make(chan struct{})
	c.SetupUpdates("0.0.9", false, func() { close(done) })

	st := c.CheckUpdate(context.Background())
	fmt.Printf("current %s, latest %s, available %v, canApply %v\n", st.Current, st.Latest, st.Available, st.CanApply)
	if err := c.ApplyUpdate(context.Background()); err != nil {
		e := apperr.From(err)
		fail(fmt.Errorf("%s %v: %v", e.Code, e.Params, err))
	}
	select {
	case <-done:
		fmt.Println("quit called; the new version starts once this exits")
	case <-time.After(10 * time.Second):
		fail(fmt.Errorf("quit was never called"))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "harness:", err)
	os.Exit(1)
}
