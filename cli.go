package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/term"

	"hantra/internal/app"
	"hantra/internal/apperr"
	"hantra/internal/core"
	"hantra/internal/events"
	"hantra/internal/mcp"
	"hantra/internal/portal"
	"hantra/internal/update"
	"hantra/internal/vault"
)

func usage(w io.Writer) {
	fmt.Fprintf(w, `Hantra %s: build locally, deliver anywhere.

Usage:
  hantra                 open the app
  hantra serve [flags]   run the web portal without a window
  hantra password        set the web portal password
  hantra assistants <off|read|deploy> [--no-confirm]
                         set AI assistant access (for headless use)
  hantra mcp             connect an AI assistant (started by the assistant)
  hantra update [--check]
                         update to the newest release
  hantra version         print the version

Run "hantra serve -h" for the portal's options.
`, app.Version)
}

// command runs a subcommand and returns the exit code.
func command(dataDir, name string, args []string) int {
	switch name {
	case "mcp":
		// The stdio bridge AI assistants launch. It never opens the database
		// or the vault; it only relays to the running Hantra.
		if err := mcp.Bridge(dataDir, os.Stdin, os.Stdout, launchApp); err != nil {
			return 1
		}
		return 0
	case "serve":
		return serve(dataDir, args)
	case "password":
		return password(dataDir, args)
	case "assistants":
		return assistants(dataDir, args)
	case "update":
		return selfUpdate(args)
	case "version", "--version", "-v":
		fmt.Println(app.Version)
		return 0
	case "help", "--help", "-h":
		usage(os.Stdout)
		return 0
	}
	// macOS passes -psn_* when an app is opened from Finder on old systems.
	if strings.HasPrefix(name, "-psn_") && !headless {
		desktop(dataDir)
		return 0
	}
	fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n", name)
	usage(os.Stderr)
	return 2
}

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func serve(dataDir string, args []string) int {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	fl.SetOutput(os.Stderr)
	addr := fl.String("addr", "", "address to listen on (default 127.0.0.1:7420, or :7420 with -network)")
	network := fl.Bool("network", false, "let other devices on your network or VPN connect (HTTPS)")
	port := fl.Int("port", portal.DefaultPort, "port to listen on")
	cert := fl.String("tls-cert", "", "your own TLS certificate (PEM)")
	key := fl.String("tls-key", "", "the certificate's private key (PEM)")
	noTLS := fl.Bool("no-tls", false, "plain HTTP off this computer; only behind a TLS proxy or VPN")
	var hosts listFlag
	fl.Var(&hosts, "host", "extra host name you open the portal by, e.g. hantra.example.com (repeatable)")
	fl.Usage = func() {
		fmt.Fprint(os.Stderr, `Run Hantra's web portal without a window, for an always on computer.

Usage: hantra serve [flags]

Examples:
  hantra serve                      this computer only, http://localhost:7420
  hantra serve -network             phones and laptops on your network or Tailscale
  hantra serve -network -tls-cert cert.pem -tls-key key.pem

Flags:
`)
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *port < 1 || *port > 65535 {
		fmt.Fprintln(os.Stderr, "The port must be between 1 and 65535.")
		return 2
	}
	if *addr == "" {
		*addr = "127.0.0.1:" + strconv.Itoa(*port)
		if *network {
			*addr = ":" + strconv.Itoa(*port)
		}
	}

	if !lock(dataDir) {
		fmt.Fprintln(os.Stderr, "Hantra is already open on this computer. Turn on the web portal in its Settings instead.")
		return 1
	}
	var gw *portal.Manager
	c, err := core.New(dataDir, vault.OSKeyring{}, events.Func(func(name string, data any) {
		if gw != nil {
			gw.Emit(name, data)
		}
	}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not open Hantra's data: %v\n", err)
		return 1
	}
	defer c.Close()
	gw = portal.New(c, portalFS(), app.Version)
	svc := app.New(c, gw)
	gw.Bind(svc.Receivers(), svc.PortalGuard)

	if !gw.HasPassword() {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			fmt.Fprintln(os.Stderr, "Set a password first: hantra password")
			return 1
		}
		fmt.Println("Choose a password for the web portal. You will sign in with it from your browser.")
		if code := askPassword(gw); code != 0 {
			return code
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c.SetupUpdates(app.Version, headless, nil)
	go c.Watch(ctx)
	go c.WatchUpdates(ctx)
	_ = c.SyncMCP(app.Version)

	err = gw.Start(portal.Options{Addr: *addr, TLSCert: *cert, TLSKey: *key, NoTLS: *noTLS, Hosts: hosts})
	if err != nil {
		e := apperr.From(err)
		switch e.Code {
		case apperr.PortalPortBusy:
			fmt.Fprintf(os.Stderr, "Port %s is already in use. Pick another with -port.\n", e.Params["port"])
		default:
			fmt.Fprintf(os.Stderr, "Could not start the portal: %v\n", err)
		}
		return 1
	}
	st := gw.Status()
	fmt.Println("Hantra web portal is running. Open:")
	for _, u := range st.URLs {
		fmt.Println("  " + u)
	}
	if st.Fingerprint != "" && *cert == "" {
		fmt.Println("\nYour browser will warn about the certificate once. Check that it shows this fingerprint:")
		fmt.Println("  SHA-256 " + st.Fingerprint)
	}
	if *noTLS && !strings.HasPrefix(*addr, "127.") && !strings.HasPrefix(*addr, "localhost") {
		fmt.Println("\nWarning: plain HTTP. Only use this behind a TLS proxy or a VPN such as Tailscale.")
	}
	fmt.Println("\nPress Ctrl+C to stop.")
	<-ctx.Done()
	gw.Close()
	return 0
}

func password(dataDir string, args []string) int {
	fromStdin := len(args) > 0 && args[0] == "--stdin"
	if !lock(dataDir) {
		fmt.Fprintln(os.Stderr, "Hantra is open on this computer. Set the password in its Settings, under Web portal.")
		return 1
	}
	c, err := core.New(dataDir, vault.OSKeyring{}, events.Func(func(string, any) {}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not open Hantra's data: %v\n", err)
		return 1
	}
	defer c.Close()
	gw := portal.New(c, portalFS(), app.Version)
	if fromStdin {
		line, err := bufio.NewReader(io.LimitReader(os.Stdin, 4096)).ReadString('\n')
		if err != nil && err != io.EOF {
			return 1
		}
		if err := gw.SetPassword(strings.TrimRight(line, "\r\n")); err != nil {
			fmt.Fprintln(os.Stderr, passwordProblem(err))
			return 1
		}
		fmt.Println("Password saved. Every browser was signed out.")
		return 0
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "Run this in a terminal, or pipe the password with --stdin.")
		return 1
	}
	return askPassword(gw)
}

func askPassword(gw *portal.Manager) int {
	for range 3 {
		fmt.Print("New password: ")
		a, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return 1
		}
		if err := portal.CheckPassword(string(a)); err != nil {
			fmt.Println(passwordProblem(err))
			continue
		}
		fmt.Print("Type it again: ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return 1
		}
		if string(a) != string(b) {
			fmt.Println("The two passwords are different. Try again.")
			continue
		}
		if err := gw.SetPassword(string(a)); err != nil {
			fmt.Println(passwordProblem(err))
			return 1
		}
		fmt.Println("Password saved.")
		return 0
	}
	return 1
}

func passwordProblem(err error) string {
	e := apperr.From(err)
	switch e.Params["reason"] {
	case "tooShort":
		return fmt.Sprintf("Use at least %d characters.", portal.MinPassword)
	case "tooLong":
		return fmt.Sprintf("Use at most %d characters.", portal.MaxPassword)
	case "required":
		return "The password cannot be empty."
	case "format":
		return "The password cannot contain line breaks."
	}
	return "Could not save the password: " + err.Error()
}

// assistants sets AI assistant access from the command line, for machines
// without a window. The portal cannot change it, on purpose.
func assistants(dataDir string, args []string) int {
	if len(args) == 0 || (args[0] != "off" && args[0] != "read" && args[0] != "deploy") {
		fmt.Fprintln(os.Stderr, "Usage: hantra assistants <off|read|deploy> [--no-confirm]")
		return 2
	}
	confirm := "1"
	if len(args) > 1 && args[1] == "--no-confirm" {
		confirm = "0"
	}
	if !lock(dataDir) {
		fmt.Fprintln(os.Stderr, "Hantra is running. Stop it first (or set this in its Settings), then run this again.")
		return 1
	}
	c, err := core.New(dataDir, vault.OSKeyring{}, events.Func(func(string, any) {}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not open Hantra's data: %v\n", err)
		return 1
	}
	defer c.Close()
	if err := c.DB.SetSetting("mcp_level", args[0]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := c.DB.SetSetting("mcp_confirm", confirm); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	switch {
	case args[0] == "off":
		fmt.Println("Assistant access is off.")
	case args[0] == "deploy" && confirm == "1":
		fmt.Println("Assistants can deploy. Each change waits for your Allow in the app or the web portal.")
	case args[0] == "deploy":
		fmt.Println("Assistants can deploy without asking.")
	default:
		fmt.Println("Assistants can read projects, servers and logs.")
	}
	fmt.Println("Start or restart `hantra serve` to apply.")
	return 0
}

// selfUpdate replaces this binary with the newest release after checking
// it against the release's SHA256SUMS.
func selfUpdate(args []string) int {
	fl := flag.NewFlagSet("update", flag.ContinueOnError)
	fl.SetOutput(os.Stderr)
	checkOnly := fl.Bool("check", false, "only say whether a new version is out")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ua := "Hantra/" + app.Version
	rel, err := update.Latest(ctx, ua)
	switch {
	case errors.Is(err, update.ErrNoRelease):
		fmt.Println("No release is published yet.")
		return 0
	case err != nil:
		fmt.Fprintf(os.Stderr, "Could not reach GitHub: %v\n", err)
		return 1
	case !update.Newer(app.Version, rel.Version):
		fmt.Printf("Hantra %s is up to date.\n", app.Version)
		return 0
	}
	fmt.Printf("Hantra %s is out (this is %s).\n%s\n", rel.Version, app.Version, rel.URL)
	if *checkOnly {
		return 0
	}
	plan := update.PlanFor(headless)
	if plan.Method != update.Binary {
		if headless {
			fmt.Printf("Update with:\n  %s\n", update.InstallCommand)
		} else {
			fmt.Println("Update from the app: Settings, Updates.")
		}
		return 1
	}
	dir, err := os.MkdirTemp("", "hantra-update-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	tty := term.IsTerminal(int(os.Stderr.Fd()))
	file, err := update.Fetch(ctx, rel, plan.Asset, dir, ua, func(done, total int64) {
		if tty && total > 0 {
			fmt.Fprintf(os.Stderr, "\rDownloading %d%%", done*100/total)
		}
	})
	if tty {
		fmt.Fprintln(os.Stderr)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Download failed: %v\n", err)
		return 1
	}
	if _, err := update.Apply(ctx, plan, file); err != nil {
		if errors.Is(err, update.ErrPermission) {
			fmt.Fprintf(os.Stderr, "Hantra is installed in %s, which needs admin rights. Run: sudo hantra update\n", filepath.Dir(plan.Target))
		} else {
			fmt.Fprintf(os.Stderr, "Could not install the update: %v\n", err)
		}
		return 1
	}
	fmt.Printf("Updated to %s.", rel.Version)
	if _, err := os.Stat("/etc/systemd/system/hantra.service"); err == nil {
		fmt.Println(" Restart the service to use it: sudo systemctl restart hantra")
	} else {
		fmt.Println(" Restart hantra serve to use it.")
	}
	return 0
}
