package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"hantra/internal/app"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/portal"
	"hantra/internal/sysx"
	"hantra/internal/update"
	"hantra/internal/vault"
)

//go:embed all:frontend/dist
var assets embed.FS

// The browser build of the same interface, served by the web portal.
//
//go:embed all:frontend/dist-portal
var portalAssets embed.FS

func main() {
	sysx.FixPath()
	dataDir, err := sysx.DataDir()
	if err != nil {
		log.Fatal(err)
	}

	update.CleanupOld()
	if len(os.Args) > 1 {
		attachConsole()
		os.Exit(command(dataDir, os.Args[1], os.Args[2:]))
	}
	if headless {
		usage(os.Stdout)
		return
	}
	desktop(dataDir)
}

func portalFS() fs.FS {
	sub, err := fs.Sub(portalAssets, "frontend/dist-portal")
	if err != nil {
		log.Fatal(err)
	}
	return sub
}

// lock stops two copies of Hantra from sharing one data folder.
func lock(dataDir string) bool {
	ok, err := sysx.LockDataDir(dataDir)
	if err != nil {
		log.Printf("lock: %v", err)
		return true
	}
	return ok
}

func desktop(dataDir string) {
	if !lock(dataDir) {
		fmt.Fprintln(os.Stderr, "Hantra is already running on this computer, maybe as `hantra serve`.")
		os.Exit(1)
	}

	var wapp *application.App
	var gw *portal.Manager
	emitter := events.Func(func(name string, data any) {
		if wapp != nil {
			wapp.Event.Emit(name, data)
		}
		if gw != nil {
			gw.Emit(name, data)
		}
	})
	c, err := core.New(dataDir, vault.OSKeyring{}, emitter)
	if err != nil {
		log.Fatal(err)
	}
	gw = portal.New(c, portalFS(), app.Version)
	services := app.New(c, gw)
	gw.Bind(services.Receivers(), services.PortalGuard)

	ctx, stop := context.WithCancel(context.Background())
	wapp = application.New(application.Options{
		Name:        "Hantra",
		Description: "Build locally. Deliver anywhere.",
		Services:    services.Services(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			stop()
			gw.Close()
			c.Close()
		},
	})

	wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Hantra",
		Width:     1240,
		Height:    800,
		MinWidth:  980,
		MinHeight: 640,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 52,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(20, 20, 19),
		URL:              "/",
	})

	c.SetupUpdates(app.Version, false, func() { wapp.Quit() })
	go c.Watch(ctx)
	go c.WatchUpdates(ctx)
	if err := c.SyncMCP(app.Version); err != nil {
		log.Printf("assistant access: %v", err)
	}
	if err := gw.Sync(); err != nil {
		log.Printf("web portal: %v", err)
	}

	if err := wapp.Run(); err != nil {
		log.Fatal(err)
	}
}

// launchApp starts the Hantra window in the background for the MCP bridge.
func launchApp() error {
	if headless {
		return fmt.Errorf("no window in this build")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		if i := strings.Index(exe, ".app/"); i > 0 {
			return exec.Command("open", "-g", "-a", exe[:i+4]).Run()
		}
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}
