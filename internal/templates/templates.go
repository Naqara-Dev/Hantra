// Package templates renders the files Hantra writes into a project:
// Dockerfile.hantra, .dockerignore, config/deploy.yml and .kamal/secrets.
package templates

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"text/template"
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

var tpl = template.Must(template.New("").Funcs(template.FuncMap{"q": Quote}).ParseFS(files, "files/*.tmpl"))

// Quote renders a YAML safe double quoted scalar (JSON strings are valid YAML).
func Quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

type DockerfileData struct {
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

// Dockerfile renders the template for a framework (nextjs, vite, node, static).
func Dockerfile(framework string, d DockerfileData) ([]byte, error) {
	name := "Dockerfile." + framework + ".tmpl"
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
}

func DeployYML(d DeployData) ([]byte, error) {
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
