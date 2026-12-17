// Package detect looks at a project folder and guesses how to build it.
package detect

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	Dockerfile = "dockerfile"
	NextJS     = "nextjs"
	Vite       = "vite"
	Node       = "node"
	Static     = "static"
	Unknown    = "unknown"
)

type Result struct {
	Framework      string `json:"framework"`
	PackageManager string `json:"packageManager"`
	AppPort        int    `json:"appPort"`
	HasDockerfile  bool   `json:"hasDockerfile"`
	NextStandalone bool   `json:"nextStandalone"`
	HasBuildScript bool   `json:"hasBuildScript"`
	OutputDir      string `json:"outputDir"`
	Name           string `json:"name"`
	IsGitRepo      bool   `json:"isGitRepo"`
}

type packageJSON struct {
	Name            string            `json:"name"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p *packageJSON) has(dep string) bool {
	_, a := p.Dependencies[dep]
	_, b := p.DevDependencies[dep]
	return a || b
}

var serverDeps = []string{"express", "fastify", "hono", "@hono/node-server", "koa", "@nestjs/core", "h3", "elysia"}

// StaticPort is where the generated static image (nginx unprivileged)
// listens. Non root containers cannot bind port 80.
const StaticPort = 8080

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func Detect(dir string) (*Result, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if err == nil {
			err = os.ErrNotExist
		}
		return nil, err
	}
	r := &Result{Framework: Unknown, Name: filepath.Base(dir), IsGitRepo: exists(dir, ".git")}
	r.PackageManager = packageManager(dir)

	var pkg *packageJSON
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		pkg = &packageJSON{}
		if json.Unmarshal(b, pkg) != nil {
			pkg = nil
		}
	}
	if pkg != nil {
		if pkg.Name != "" {
			r.Name = pkg.Name
		}
		_, r.HasBuildScript = pkg.Scripts["build"]
	} else {
		r.PackageManager = ""
	}

	if exists(dir, "Dockerfile") {
		r.HasDockerfile = true
		r.Framework = Dockerfile
		r.AppPort = dockerfileExpose(dir)
		if r.AppPort == 0 {
			r.AppPort = 3000
		}
		return r, nil
	}

	if pkg != nil {
		start := pkg.Scripts["start"]
		serverish := false
		for _, d := range serverDeps {
			if pkg.has(d) {
				serverish = true
			}
		}
		if start != "" && !strings.HasPrefix(strings.TrimSpace(start), "vite") {
			serverish = true
		}
		switch {
		case pkg.has("next"):
			r.Framework = NextJS
			r.AppPort = 3000
			r.NextStandalone = nextStandalone(dir)
			return r, nil
		case pkg.has("vite") && !serverish:
			r.Framework = Vite
			r.AppPort = StaticPort
			r.OutputDir = viteOutDir(dir)
			return r, nil
		case serverish:
			r.Framework = Node
			r.AppPort = envPort(dir)
			return r, nil
		}
	}

	if exists(dir, "index.html") {
		r.Framework = Static
		r.AppPort = StaticPort
		r.PackageManager = ""
		return r, nil
	}
	r.AppPort = 3000
	return r, nil
}

func packageManager(dir string) string {
	switch {
	case exists(dir, "pnpm-lock.yaml"):
		return "pnpm"
	case exists(dir, "yarn.lock"):
		return "yarn"
	case exists(dir, "bun.lockb"), exists(dir, "bun.lock"):
		return "bun"
	default:
		return "npm"
	}
}

var standaloneRe = regexp.MustCompile(`output\s*:\s*["'` + "`" + `]standalone["'` + "`" + `]`)

func nextStandalone(dir string) bool {
	for _, n := range []string{"next.config.js", "next.config.mjs", "next.config.ts", "next.config.cjs", "next.config.mts"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil && standaloneRe.Match(b) {
			return true
		}
	}
	return false
}

var outDirRe = regexp.MustCompile(`outDir\s*:\s*["'` + "`" + `]([^"'` + "`" + `]+)["'` + "`" + `]`)

func viteOutDir(dir string) string {
	for _, n := range []string{"vite.config.ts", "vite.config.js", "vite.config.mjs", "vite.config.mts"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			if m := outDirRe.FindSubmatch(b); m != nil {
				return strings.TrimPrefix(string(m[1]), "./")
			}
		}
	}
	return "dist"
}

func envPort(dir string) int {
	for _, n := range []string{".env", ".env.production", ".env.local"} {
		f, err := os.Open(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "))
			if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "PORT" {
				if p, err := strconv.Atoi(strings.Trim(strings.TrimSpace(v), `"'`)); err == nil && p > 0 && p < 65536 {
					f.Close()
					return p
				}
			}
		}
		f.Close()
	}
	return 3000
}

var exposeRe = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d+)`)

func dockerfileExpose(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		return 0
	}
	if m := exposeRe.FindSubmatch(b); m != nil {
		p, _ := strconv.Atoi(string(m[1]))
		return p
	}
	return 0
}
