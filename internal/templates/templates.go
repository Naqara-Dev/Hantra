// Package templates renders the files Hantra writes into a project:
// Dockerfile.hantra, .dockerignore, config/deploy.yml and .kamal/secrets.
package templates

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"hantra/internal/apperr"
	"strings"
	"text/template"

	"hantra/internal/detect"
)

//go:embed files/*
var files embed.FS

// Pinned images. Bump deliberately and record it in README.md.
const (
	NodeImage       = "node:26.14.0-alpine3.23"
	NginxImage      = "nginxinc/nginx-unprivileged:1.30.6-alpine"
	CorepackVersion = "0.37.0"
	BunVersion      = "1.4.5"
)

// Images pins the base image of every other stack.
var Images = map[string]string{
	"bun":        "oven/bun:1.4.5-alpine",
	"deno":       "denoland/deno:2.9.9",
	"python":     "python:3.14.11-slim-trixie",
	"go":         "golang:1.27.5-alpine3.25",
	"alpine":     "alpine:3.25.1",
	"rust":       "rust:1.100.1-slim-trixie",
	"debian":     "debian:trixie-20261123-slim",
	"frankenphp": "dunglas/frankenphp:1.14.1-php8.4.28-trixie",
	"composer":   "composer:2.11.4",
	"ruby":       "ruby:3.4.13-slim-trixie",
	"jdk":        "eclipse-temurin:21.0.13_9-jdk-noble",
	"jre":        "eclipse-temurin:21.0.13_9-jre-noble",
	"maven":      "maven:3.9.16-eclipse-temurin-21",
	"gradle":     "gradle:8.14.9-jdk21-noble",
	"elixir":     "hexpm/elixir:1.19.7-erlang-28.5.0.10-debian-trixie-20261123-slim",
}

// Python tools, pinned like the images.
var PyTools = map[string]string{"uv": "0.13.17", "poetry": "2.5.3", "pipenv": "2026.14.1"}

// Dotnet pins the SDK and ASP.NET runtime per channel.
var Dotnet = map[string][2]string{
	"8.0":  {"mcr.microsoft.com/dotnet/sdk:8.0.428-noble", "mcr.microsoft.com/dotnet/aspnet:8.0.34-noble"},
	"9.0":  {"mcr.microsoft.com/dotnet/sdk:9.0.321-noble", "mcr.microsoft.com/dotnet/aspnet:9.0.23-noble"},
	"10.0": {"mcr.microsoft.com/dotnet/sdk:10.0.405-noble", "mcr.microsoft.com/dotnet/aspnet:10.0.16-noble"},
}

var tpl = template.Must(template.New("").Funcs(template.FuncMap{
	"q":      Quote,
	"img":    func(k string) string { return Images[k] },
	"pytool": func(k string) string { return k + "==" + PyTools[k] },
	"exec":   ExecForm,
	"sdk":    func(ch string) string { return Dotnet[dotnetChannel(ch)][0] },
	"aspnet": func(ch string) string { return Dotnet[dotnetChannel(ch)][1] },
}).ParseFS(files, "files/*.tmpl"))

func dotnetChannel(ch string) string {
	if _, ok := Dotnet[ch]; ok {
		return ch
	}
	return "10.0"
}

// ExecForm renders a start command as a JSON exec array. Plain commands
// are split on spaces; anything with shell syntax or variables runs
// through sh, with exec so the app receives signals directly.
func ExecForm(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	var parts []string
	if strings.ContainsAny(cmd, "$&|;<>()`'\"*?~") {
		if !strings.ContainsAny(cmd, "&|;") && !strings.HasPrefix(cmd, "exec ") {
			cmd = "exec " + cmd
		}
		parts = []string{"sh", "-c", cmd}
	} else {
		parts = strings.Fields(cmd)
	}
	b, _ := json.Marshal(parts)
	return string(b)
}

// Quote renders a YAML safe double quoted scalar (JSON strings are valid YAML).
func Quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Hints are the stack details detection found (see detect.Hints).
type Hints = detect.Hints

type DockerfileData struct {
	Hints
	Stack      string
	Image      string // prebuilt image for the image stack
	NodeImage  string
	NginxImage string
	PMSetup    string
	LockFiles  string
	InstallCmd string
	RunScript  string
	HasBuild   bool
	Port       int
	OutputDir  string
	BuildArgs  []string
	Standalone bool
}

// NewDockerfileData fills package manager specific commands.
func NewDockerfileData(pm string, hasBuild bool, port int, outputDir string, standalone bool, buildArgs []string) DockerfileData {
	d := DockerfileData{NodeImage: NodeImage, NginxImage: NginxImage, HasBuild: hasBuild, Port: port,
		OutputDir: outputDir, Standalone: standalone, BuildArgs: buildArgs}
	if d.OutputDir == "" {
		d.OutputDir = "dist"
	}
	corepack := "npm install -g corepack@" + CorepackVersion + " && corepack enable"
	switch pm {
	case "pnpm":
		d.PMSetup = corepack
		d.LockFiles = "package.json pnpm-lock.yaml* pnpm-workspace.yaml* .npmrc*"
		d.InstallCmd = "pnpm install --frozen-lockfile"
		d.RunScript = "pnpm run"
	case "yarn":
		d.PMSetup = corepack
		d.LockFiles = "package.json yarn.lock* .yarnrc.yml* .npmrc*"
		d.InstallCmd = "yarn install --frozen-lockfile"
		d.RunScript = "yarn run"
	case "bun":
		d.PMSetup = "npm install -g bun@" + BunVersion
		d.LockFiles = "package.json bun.lock* bun.lockb* .npmrc*"
		d.InstallCmd = "bun install --frozen-lockfile"
		d.RunScript = "bun run"
	default:
		d.LockFiles = "package.json package-lock.json* npm-shrinkwrap.json* .npmrc*"
		d.InstallCmd = "if [ -f package-lock.json ] || [ -f npm-shrinkwrap.json ]; then npm ci; else npm install; fi"
		d.RunScript = "npm run"
	}
	return d
}

// Dockerfile renders the template for a stack key (see detect.Stacks).
func Dockerfile(framework string, d DockerfileData) ([]byte, error) {
	s, ok := detect.Lookup(framework)
	if !ok {
		return nil, fmt.Errorf("no Dockerfile template for %q", framework)
	}
	d.Stack = framework
	name := "Dockerfile." + s.Template + ".tmpl"
	if tpl.Lookup(name) == nil {
		return nil, fmt.Errorf("no Dockerfile template for %q", framework)
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, d); err != nil {
		return nil, err
	}
	return collapseBlankLines(buf.Bytes()), nil
}

func DockerIgnore() []byte {
	var buf bytes.Buffer
	_ = tpl.ExecuteTemplate(&buf, "dockerignore.tmpl", nil)
	return buf.Bytes()
}

type KV struct {
	Key   string
	Value string
}

type DeployData struct {
	Service    string
	Host       string
	Domain     string
	SSL        bool
	AppPort    int
	HealthPath string
	Arch       string
	Dockerfile string
	BuildArgs  []KV
	SSHUser    string
	SSHPort    int
	EnvClear   []KV
	SecretKeys []string
	// RegistryPort of the local Kamal registry; 0 means DefaultRegistryPort.
	RegistryPort int
	// ProxyPort > 0 runs kamal-proxy on 127.0.0.1 behind another web server.
	ProxyPort int
}

// ProxyHTTPSPort is kamal-proxy's second port in shared mode.
func (d DeployData) ProxyHTTPSPort() int { return d.ProxyPort + 1 }

// DefaultRegistryPort is where Kamal's local registry listens unless an
// existing one on this computer already uses another port.
const DefaultRegistryPort = 5555

// Arches Kamal can build for. Anything else, say a strange reply from a
// server's uname, is refused instead of being written into the config.
var Arches = map[string]bool{"amd64": true, "arm64": true}

func DeployYML(d DeployData) ([]byte, error) {
	if d.RegistryPort == 0 {
		d.RegistryPort = DefaultRegistryPort
	}
	if !Arches[d.Arch] {
		return nil, apperr.New(apperr.ArchMismatch, "arch", d.Arch)
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "deploy.yml.tmpl", d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func Secrets(secretKeys []string) ([]byte, error) {
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "secrets.tmpl", struct{ SecretKeys []string }{secretKeys}); err != nil {
		return nil, err
	}
	return append(buf.Bytes(), '\n'), nil
}

func collapseBlankLines(b []byte) []byte {
	for bytes.Contains(b, []byte("\n\n\n")) {
		b = bytes.ReplaceAll(b, []byte("\n\n\n"), []byte("\n\n"))
	}
	return append(bytes.TrimSpace(b), '\n')
}
