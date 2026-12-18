// Package dockerx talks to the local Docker through the docker CLI.
//
// The CLI (not the Engine API client) is used on purpose: it follows the
// user's active docker context, so Docker Desktop, OrbStack, Colima and
// Rancher Desktop all work without Hantra guessing socket paths. See
// docs/adr/0001-kamal-runner.md.
package dockerx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"hantra/internal/apperr"
)

type Status struct {
	Installed     bool   `json:"installed"`
	Running       bool   `json:"running"`
	ClientVersion string `json:"clientVersion"`
	ServerVersion string `json:"serverVersion"`
	Platform      string `json:"platform"`
	Context       string `json:"context"`
	Arch          string `json:"arch"`
}

func Bin() (string, error) {
	p, err := exec.LookPath("docker")
	if err != nil {
		return "", apperr.New(apperr.DockerNotInstalled)
	}
	return p, nil
}

func command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	bin, err := Bin()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	return cmd, nil
}

func Check(ctx context.Context) (*Status, error) {
	st := &Status{}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd, err := command(ctx, "version", "--format", "{{json .}}")
	if err != nil {
		return st, nil
	}
	st.Installed = true
	out, _ := cmd.Output()
	var v struct {
		Client struct {
			Version string `json:"Version"`
			Context string `json:"Context"`
		} `json:"Client"`
		Server *struct {
			Version  string `json:"Version"`
			Arch     string `json:"Arch"`
			Platform struct {
				Name string `json:"Name"`
			} `json:"Platform"`
		} `json:"Server"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(firstJSONLine(out)), &v); err == nil {
		st.ClientVersion = v.Client.Version
		st.Context = v.Client.Context
		if v.Server != nil && v.Server.Version != "" {
			st.Running = true
			st.ServerVersion = v.Server.Version
			st.Platform = v.Server.Platform.Name
			st.Arch = v.Server.Arch
		}
	}
	return st, nil
}

func firstJSONLine(b []byte) []byte {
	for _, line := range bytes.Split(b, []byte("\n")) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) {
			return line
		}
	}
	return b
}

// Require returns an error code when Docker is missing or stopped.
func Require(ctx context.Context) error {
	st, err := Check(ctx)
	if err != nil {
		return err
	}
	if !st.Installed {
		return apperr.New(apperr.DockerNotInstalled)
	}
	if !st.Running {
		return apperr.New(apperr.DockerNotRunning)
	}
	return nil
}

func ImageExists(ctx context.Context, image string) bool {
	cmd, err := command(ctx, "image", "inspect", "--format", "{{.Id}}", image)
	if err != nil {
		return false
	}
	return cmd.Run() == nil
}

type PullProgress struct {
	Image    string  `json:"image"`
	Layers   int     `json:"layers"`
	Done     int     `json:"done"`
	Fraction float64 `json:"fraction"`
	Line     string  `json:"line"`
	Finished bool    `json:"finished"`
}

var layerRe = regexp.MustCompile(`^([0-9a-f]{12}): (.+)$`)

// Pull pulls an image and reports layer based progress.
func Pull(ctx context.Context, image string, onProgress func(PullProgress)) error {
	cmd, err := command(ctx, "pull", image)
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	var tail []string
	layers := map[string]string{}
	go func() {
		_ = cmd.Wait()
		pw.Close()
	}()
	sc := bufio.NewScanner(pr)
	sc.Split(ScanLinesCR)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		tail = append(tail, line)
		if len(tail) > 20 {
			tail = tail[1:]
		}
		if m := layerRe.FindStringSubmatch(line); m != nil {
			layers[m[1]] = m[2]
		}
		done := 0
		for _, s := range layers {
			if strings.HasPrefix(s, "Pull complete") || strings.HasPrefix(s, "Already exists") {
				done++
			}
		}
		p := PullProgress{Image: image, Layers: len(layers), Done: done, Line: line}
		if len(layers) > 0 {
			p.Fraction = float64(done) / float64(len(layers))
		}
		if onProgress != nil {
			onProgress(p)
		}
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !ImageExists(context.Background(), image) {
			return apperr.Wrap(apperr.KamalImageMissing, errors.New(strings.Join(tail, "\n")))
		}
	}
	if onProgress != nil {
		onProgress(PullProgress{Image: image, Fraction: 1, Finished: true})
	}
	return nil
}

// ScanLinesCR splits on \n and on a lone \r (progress redraws).
func ScanLinesCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\n' {
			return i + 1, bytes.TrimSuffix(data[:i], []byte("\r")), nil
		}
		if b == '\r' {
			if i+1 < len(data) {
				if data[i+1] == '\n' {
					return i + 2, data[:i], nil
				}
				return i + 1, data[:i], nil
			}
			if !atEOF {
				return 0, nil, nil
			}
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// RunSpec describes one throwaway container run.
type RunSpec struct {
	Name    string
	Image   string
	Args    []string          // arguments after the image (the Kamal command)
	Mounts  [][2]string       // host path, container path
	Env     map[string]string // passed by name; values never appear in argv
	Network string
	Workdir string
	OnLine  func(line string)
}

// Run starts the container, streams every output line and returns the
// exit code. Cancelling ctx kills the container.
func Run(ctx context.Context, spec RunSpec) (int, error) {
	bin, err := Bin()
	if err != nil {
		return -1, err
	}
	args := []string{"run", "--rm", "--name", spec.Name}
	if spec.Network != "" {
		args = append(args, "--network", spec.Network)
	}
	for _, m := range spec.Mounts {
		args = append(args, "-v", m[0]+":"+m[1])
	}
	if spec.Workdir != "" {
		args = append(args, "-w", spec.Workdir)
	}
	env := os.Environ()
	for k, v := range spec.Env {
		args = append(args, "-e", k)
		env = append(env, k+"="+v)
	}
	args = append(args, spec.Image)
	args = append(args, spec.Args...)

	cmd := exec.Command(bin, args...)
	hideWindow(cmd)
	cmd.Env = env
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			k := exec.Command(bin, "kill", spec.Name)
			hideWindow(k)
			_ = k.Run()
			time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
		})
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-done:
		}
	}()
	waitErr := make(chan error, 1)
	go func() {
		waitErr <- cmd.Wait()
		pw.Close()
	}()
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	sc.Split(ScanLinesCR)
	for sc.Scan() {
		if spec.OnLine != nil {
			spec.OnLine(sc.Text())
		}
	}
	err = <-waitErr
	close(done)
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

// Open starts the Docker app on the laptop so the user does not have to
// find it. It knows Docker Desktop and OrbStack; the app names are fixed,
// nothing from the user reaches the command line.
func Open(ctx context.Context) error {
	st, _ := Check(ctx)
	dctx := ""
	if st != nil {
		dctx = strings.ToLower(st.Context)
	}
	var err error
	switch runtime.GOOS {
	case "darwin":
		apps := []string{"Docker", "OrbStack"}
		if strings.Contains(dctx, "orbstack") {
			apps = []string{"OrbStack", "Docker"}
		}
		if strings.Contains(dctx, "colima") {
			// Colima has no app; it starts from the command line.
			return startDetached(ctx, "colima", "start")
		}
		for _, app := range apps {
			if err = run(ctx, "open", "-a", app); err == nil {
				return nil
			}
		}
	case "windows":
		pf := os.Getenv("ProgramFiles")
		if pf == "" {
			pf = `C:\Program Files`
		}
		err = run(ctx, "cmd", "/c", "start", "", filepath.Join(pf, "Docker", "Docker", "Docker Desktop.exe"))
	default:
		err = run(ctx, "systemctl", "--user", "start", "docker-desktop")
	}
	if err != nil {
		return apperr.Wrap(apperr.DockerNotRunning, err)
	}
	return nil
}

func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	return cmd.Run()
}

func startDetached(ctx context.Context, name string, args ...string) error {
	bin, err := exec.LookPath(name)
	if err != nil {
		return apperr.Wrap(apperr.DockerNotRunning, err)
	}
	cmd := exec.Command(bin, args...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return apperr.Wrap(apperr.DockerNotRunning, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// RegistryContainer is the name Kamal gives its local registry. Every Kamal
// project on a computer shares it.
const RegistryContainer = "kamal-docker-registry"

// RegistryPort returns the host port an existing Kamal registry container
// publishes, or 0 when there is none. Kamal reuses that container whatever
// its port, so a deploy must use the same one.
func RegistryPort(ctx context.Context) (int, error) {
	cmd, err := command(ctx, "container", "inspect", "--format", "{{json .HostConfig.PortBindings}}", RegistryContainer)
	if err != nil {
		return 0, err
	}
	out, err := cmd.Output()
	if err != nil {
		return 0, nil // no such container
	}
	return parseRegistryPort(out), nil
}

func parseRegistryPort(b []byte) int {
	var bindings map[string][]struct {
		HostPort string `json:"HostPort"`
	}
	if json.Unmarshal(bytes.TrimSpace(b), &bindings) != nil {
		return 0
	}
	for _, bs := range bindings["5000/tcp"] {
		if p, err := strconv.Atoi(bs.HostPort); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return 0
}
