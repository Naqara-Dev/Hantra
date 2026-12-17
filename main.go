package main

import (
	"context"
	"embed"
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
	"hantra/internal/mcp"
	"hantra/internal/sysx"
	"hantra/internal/vault"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	sysx.FixPath()
	dataDir, err := sysx.DataDir()
	if err != nil {
		log.Fatal(err)
	}

	// `hantra mcp` is the stdio bridge AI assistants launch. It never opens
	// the database or the vault; it only relays to the running app.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := mcp.Bridge(dataDir, os.Stdin, os.Stdout, launchApp); err != nil {
			os.Exit(1)
		}
		return
	}

	var wapp *application.App
	emitter := events.Func(func(name string, data any) {
		if wapp != nil {
			wapp.Event.Emit(name, data)
		}
	})
	c, err := core.New(dataDir, vault.OSKeyring{}, emitter)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	wapp = application.New(application.Options{
		Name:        "Hantra",
		Description: "Build locally. Deliver anywhere.",
		Services:    app.Services(c),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			stop()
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

	go c.Watch(ctx)
	if err := c.SyncMCP(app.Version); err != nil {
		log.Printf("assistant access: %v", err)
	}

	if err := wapp.Run(); err != nil {
		log.Fatal(err)
	}
}

// launchApp starts the Hantra window in the background for the MCP bridge.
func launchApp() error {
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
