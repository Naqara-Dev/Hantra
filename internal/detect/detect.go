// Package detect looks at a project folder and guesses how to build it.
// It only reads small files inside the folder: it never runs anything and
// never follows a link that points outside the project.
package detect

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Result struct {
	// Framework is what Hantra builds with: a stack key, "dockerfile"
	// when the project brings its own, or "unknown".
	Framework string `json:"framework"`
	// Stack is the detected stack even when a Dockerfile wins, so the UI
	// can offer a matching template.
	Stack          string `json:"stack"`
	Language       string `json:"language"`
	PackageManager string `json:"packageManager"`
	AppPort        int    `json:"appPort"`
	HasDockerfile  bool   `json:"hasDockerfile"`
	NextStandalone bool   `json:"nextStandalone"`
	HasBuildScript bool   `json:"hasBuildScript"`
	OutputDir      string `json:"outputDir"`
	Name           string `json:"name"`
	IsGitRepo      bool   `json:"isGitRepo"`
	HealthPath     string `json:"healthPath"`
	// Notes are keys for things the user should know (detectNote.<key>).
	Notes []string `json:"notes"`
	Hints Hints    `json:"-"`
}

// Hints carry what the generated Dockerfile needs beyond the basics.
type Hints struct {
	StartCmd  string // shell command that starts the app
	Entry     string // module, package, binary, project file or release
	BuildTool string // pip|uv|poetry|pipenv|pyproject|none, maven|gradle
	Wrapper   bool   // mvnw or gradlew present
	Lock      bool   // a lockfile exists (Cargo.lock)
	Runtime   string // .NET channel, e.g. "8.0"
	AddPkgs   string // extra Python packages the start command needs
	SPA       bool   // static build falls back to index.html
	Assets    bool   // a frontend build runs before the backend build
	DocRoot   string // PHP document root relative to /app
}

// StaticPort is where the generated static image (nginx unprivileged)
// listens. Non root containers cannot bind port 80.
const StaticPort = 8080

// Pinned Python helpers installed when a start command needs them.
const (
	GunicornVersion = "27.0.1"
	UvicornVersion  = "0.58.0"
)

// maxRead bounds every file detection reads.
const maxRead = 512 << 10

type project struct {
	dir  string
	real string
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// resolve returns the real path of name if it stays inside the project.
func (p project) resolve(name string) (string, os.FileInfo, bool) {
	full := filepath.Join(p.dir, filepath.FromSlash(name))
	real, err := filepath.EvalSymlinks(full)
	if err != nil || !within(p.real, real) {
		return "", nil, false
	}
	fi, err := os.Stat(real)
	if err != nil {
		return "", nil, false
	}
	return real, fi, true
}

func (p project) has(name string) bool {
	_, _, ok := p.resolve(name)
	return ok
}

func (p project) isDir(name string) bool {
	_, fi, ok := p.resolve(name)
	return ok && fi.IsDir()
}

// read returns a small regular file, or nil.
func (p project) read(name string) []byte {
	real, fi, ok := p.resolve(name)
	if !ok || !fi.Mode().IsRegular() || fi.Size() > maxRead {
		return nil
	}
	b, err := os.ReadFile(real)
	if err != nil || len(b) > maxRead {
		return nil
	}
	return b
}

func (p project) first(names ...string) (string, []byte) {
	for _, n := range names {
		if b := p.read(n); b != nil {
			return n, b
		}
	}
	return "", nil
}

// list returns the names of entries in a directory, without following
// links to directories.
func (p project) list(name string) []os.DirEntry {
	real, fi, ok := p.resolve(name)
	if !ok || !fi.IsDir() {
		return nil
	}
	es, err := os.ReadDir(real)
	if err != nil || len(es) > 5000 {
		return nil
	}
	return es
}

type packageJSON struct {
	Name            string            `json:"name"`
	Main            string            `json:"main"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p *packageJSON) has(dep string) bool {
	if p == nil {
		return false
	}
	_, a := p.Dependencies[dep]
	_, b := p.DevDependencies[dep]
	return a || b
}

func (p *packageJSON) hasPrefix(prefix string) bool {
	if p == nil {
		return false
	}
	for _, m := range []map[string]string{p.Dependencies, p.DevDependencies} {
		for k := range m {
			if strings.HasPrefix(k, prefix) {
				return true
			}
		}
	}
	return false
}

var serverDeps = []string{"express", "fastify", "hono", "@hono/node-server", "koa", "@nestjs/core", "h3", "elysia", "@adonisjs/core", "@feathersjs/feathers", "@hapi/hapi", "restify", "polka", "sails"}

func Detect(dir string) (*Result, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if err == nil {
			err = os.ErrNotExist
		}
		return nil, err
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	p := project{dir: dir, real: real}
	r := &Result{Framework: Unknown, Stack: Unknown, Name: filepath.Base(dir), IsGitRepo: p.has(".git"), Notes: []string{}}

	var pkg *packageJSON
	if b := p.read("package.json"); b != nil {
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
	}

	detectStack(p, pkg, r)
	if s, ok := Lookup(r.Stack); ok {
		r.Language = s.Language
		if r.AppPort == 0 {
			r.AppPort = s.Port
		}
		if s.UsesPM {
			r.PackageManager = packageManager(p)
		}
	}
	if r.AppPort == 0 {
		r.AppPort = 3000
	}
	r.Framework = r.Stack

	if p.read("Dockerfile") != nil {
		r.HasDockerfile = true
		r.Framework = Dockerfile
		if port := dockerfileExpose(p); port > 0 {
			r.AppPort = port
		}
	}
	return r, nil
}

// detectStack fills Stack and the hints. Frameworks with an unmistakable
// dependency win first, then backends with their own markers, then plain
// Node, Python, PHP and static sites.
func detectStack(p project, pkg *packageJSON, r *Result) {
	if nodeFramework(p, pkg, r) {
		return
	}
	switch {
	case p.has("mix.exs"):
		elixir(p, r)
	case dotnetProject(p) != "":
		dotnet(p, r)
	case p.has("pom.xml") || p.has("build.gradle") || p.has("build.gradle.kts"):
		java(p, r)
	case p.has("Cargo.toml"):
		rust(p, r)
	case p.has("go.mod"):
		golang(p, r)
	case p.has("composer.json") && p.has("artisan"):
		php(p, pkg, r)
	case p.has("Gemfile"):
		ruby(p, pkg, r)
	case p.has("manage.py") || pythonDeps(p) != "":
		python(p, r)
	case p.has("deno.json") || p.has("deno.jsonc"):
		deno(p, r)
	case nodeServer(p, pkg, r):
	case p.has("composer.json") || p.has("index.php"):
		php(p, pkg, r)
	case p.has("main.py") || p.has("app.py"):
		python(p, r)
	case p.has("index.html"):
		r.Stack = Static
		r.AppPort = StaticPort
	}
}

func nodeFramework(p project, pkg *packageJSON, r *Result) bool {
	if pkg == nil {
		return false
	}
	h := &r.Hints
	switch {
	case pkg.has("next"):
		r.Stack = NextJS
		r.NextStandalone = nextStandalone(p)
	case pkg.has("nuxt"):
		r.Stack = Nuxt
		h.StartCmd = "node .output/server/index.mjs"
	case pkg.has("@sveltejs/kit"):
		_, cfg := p.first("svelte.config.js", "svelte.config.mjs", "svelte.config.ts")
		// SvelteKit 3 sets the adapter in the Vite config instead.
		_, vcfg := p.first("vite.config.ts", "vite.config.js", "vite.config.mjs", "vite.config.mts")
		cfg = append(append(cfg, '\n'), vcfg...)
		switch {
		case bytes.Contains(cfg, []byte("adapter-static")):
			r.Stack = SvelteKitStatic
			r.OutputDir = "build"
		default:
			r.Stack = SvelteKit
			h.StartCmd = "node build"
			if !bytes.Contains(cfg, []byte("adapter-node")) {
				r.Notes = append(r.Notes, "needsAdapterNode")
			}
		}
	case pkg.has("astro"):
		_, cfg := p.first("astro.config.mjs", "astro.config.ts", "astro.config.js", "astro.config.mts")
		if astroServerRe.Match(cfg) || pkg.has("@astrojs/node") {
			r.Stack = AstroSSR
			h.StartCmd = "node ./dist/server/entry.mjs"
			if !pkg.has("@astrojs/node") {
				r.Notes = append(r.Notes, "needsAstroNode")
			}
		} else {
			r.Stack = Astro
			r.OutputDir = outDir(cfg, "dist")
		}
	case pkg.hasPrefix("@remix-run/") || pkg.has("@react-router/dev"):
		r.Stack = Remix
		h.StartCmd = "npm run start"
	case pkg.has("@solidjs/start"):
		r.Stack = SolidStart
		h.StartCmd = "node .output/server/index.mjs"
	case pkg.has("@nestjs/core"):
		r.Stack = NestJS
		h.StartCmd = "node dist/main"
	case pkg.has("@angular/core") && p.has("angular.json"):
		out, browser := angularOutput(p.read("angular.json"))
		if pkg.has("@angular/ssr") {
			r.Stack = AngularSSR
			h.StartCmd = "node " + out + "/server/server.mjs"
			return true
		}
		r.Stack = Angular
		h.SPA = true
		r.OutputDir = out
		if browser {
			r.OutputDir = out + "/browser"
		}
	case pkg.has("react-scripts"):
		r.Stack = CRA
		h.SPA = true
		r.OutputDir = "build"
	case pkg.has("gatsby"):
		r.Stack = Gatsby
		r.OutputDir = "public"
	case pkg.has("@docusaurus/core"):
		r.Stack = Docusaurus
		r.OutputDir = "build"
	default:
		return false
	}
	return true
}

// nodeServer handles Vite apps, Bun servers and generic Node servers.
func nodeServer(p project, pkg *packageJSON, r *Result) bool {
	if pkg == nil {
		return false
	}
	start := strings.TrimSpace(pkg.Scripts["start"])
	serverish := false
	for _, d := range serverDeps {
		serverish = serverish || pkg.has(d)
	}
	if start != "" && !strings.HasPrefix(start, "vite") {
		serverish = true
	}
	switch {
	case pkg.has("vite") && !serverish:
		r.Stack = Vite
		r.Hints.SPA = true
		r.OutputDir = viteOutDir(p)
	case strings.HasPrefix(start, "bun ") || (start == "" && packageManager(p) == "bun" && (pkg.has("@types/bun") || pkg.has("bun-types"))):
		r.Stack = Bun
		if start == "" {
			main := pkg.Main
			if main == "" {
				main, _ = p.first("index.ts", "src/index.ts", "server.ts", "src/server.ts", "index.js")
			}
			if main != "" && safeArg(main) {
				r.Hints.StartCmd = "bun run " + main
			}
		}
		r.AppPort = orPort(envPort(p), 3000)
	case serverish:
		r.Stack = Node
		r.AppPort = orPort(envPort(p), 3000)
	case start == "" && pkg.Main != "" && safeArg(pkg.Main):
		r.Stack = Node
		r.Hints.StartCmd = "node " + pkg.Main
		r.AppPort = orPort(envPort(p), 3000)
	default:
		return false
	}
	return true
}

var safeArgRe = regexp.MustCompile(`^[A-Za-z0-9_./@-]+$`)

func safeArg(s string) bool { return safeArgRe.MatchString(s) && !strings.HasPrefix(s, "-") }

// Python

func pythonDeps(p project) string {
	var all []byte
	for _, n := range []string{"requirements.txt", "pyproject.toml", "Pipfile", "setup.py"} {
		all = append(all, p.read(n)...)
		all = append(all, '\n')
	}
	return strings.ToLower(strings.TrimSpace(string(all)))
}

var (
	settingsRe  = regexp.MustCompile(`DJANGO_SETTINGS_MODULE["']\s*,\s*["']([A-Za-z_][A-Za-z0-9_]*)\.settings`)
	fastapiRe   = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)\s*(?::\s*[A-Za-z_.]+\s*)?=\s*FastAPI\(`)
	flaskRe     = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*Flask\(`)
	appFactory  = regexp.MustCompile(`(?m)^def create_app\(`)
	pyModuleRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)
	djangoDepRe = regexp.MustCompile(`(?m)(^|["'\s])django([<>=~!\[;\s"']|$)`)
)

var pyCandidates = []string{"main.py", "app.py", "server.py", "api.py", "wsgi.py", "asgi.py", "app/main.py", "app/app.py", "app/__init__.py", "src/main.py", "src/app.py", "src/app/main.py", "api/main.py", "backend/main.py"}

// pyApp finds the module and variable that holds the app object.
func pyApp(p project, re *regexp.Regexp) (dir, module, obj string) {
	for _, f := range pyCandidates {
		b := p.read(f)
		if b == nil {
			continue
		}
		var o string
		if m := re.FindSubmatch(b); m != nil {
			o = string(m[1])
		} else if re == flaskRe && appFactory.Match(b) {
			o = "create_app()"
		} else {
			continue
		}
		f = strings.TrimSuffix(f, ".py")
		if strings.HasPrefix(f, "src/") {
			dir, f = "src", strings.TrimPrefix(f, "src/")
		}
		f = strings.TrimSuffix(f, "/__init__")
		mod := strings.ReplaceAll(f, "/", ".")
		if pyModuleRe.MatchString(mod) {
			return dir, mod, o
		}
	}
	return "", "", ""
}

func python(p project, r *Result) {
	deps := pythonDeps(p)
	h := &r.Hints
	r.AppPort = 8000
	switch {
	case p.has("uv.lock"):
		h.BuildTool = "uv"
	case p.has("poetry.lock"):
		h.BuildTool = "poetry"
	case p.has("Pipfile.lock"):
		h.BuildTool = "pipenv"
	case p.has("requirements.txt"):
		h.BuildTool = "pip"
	case p.has("pyproject.toml"):
		h.BuildTool = "pyproject"
	default:
		h.BuildTool = "none"
	}
	switch {
	case p.has("manage.py") || djangoDepRe.MatchString(deps):
		r.Stack = Django
		mod := ""
		if m := settingsRe.FindSubmatch(p.read("manage.py")); m != nil {
			mod = string(m[1])
		}
		if mod == "" {
			for _, e := range p.list(".") {
				if e.IsDir() && p.has(e.Name()+"/wsgi.py") && pyModuleRe.MatchString(e.Name()) {
					mod = e.Name()
					break
				}
			}
		}
		if mod != "" {
			h.Entry = mod
			h.StartCmd = "gunicorn " + mod + ".wsgi:application --bind 0.0.0.0:$PORT --workers 2"
		}
	case strings.Contains(deps, "fastapi"):
		r.Stack = FastAPI
		if dir, mod, obj := pyApp(p, fastapiRe); mod != "" {
			h.Entry = mod + ":" + obj
			h.StartCmd = "uvicorn " + h.Entry + " --host 0.0.0.0 --port $PORT --proxy-headers"
			if dir != "" {
				h.StartCmd += " --app-dir " + dir
			}
		}
	case strings.Contains(deps, "flask"):
		r.Stack = Flask
		if dir, mod, obj := pyApp(p, flaskRe); mod != "" {
			h.Entry = mod + ":" + obj
			h.StartCmd = "gunicorn '" + h.Entry + "' --bind 0.0.0.0:$PORT --workers 2"
			if dir != "" {
				h.StartCmd += " --chdir " + dir
			}
		}
	default:
		r.Stack = Python
		if f, _ := p.first("main.py", "app.py", "server.py", "run.py"); f != "" {
			h.StartCmd = "python " + f
		}
	}
	if cmd := procfileWeb(p); cmd != "" {
		h.StartCmd = cmd
	}
	if h.StartCmd == "" {
		r.Notes = append(r.Notes, "needsStartCommand")
	}
	var add []string
	if strings.HasPrefix(h.StartCmd, "gunicorn ") && !strings.Contains(deps, "gunicorn") {
		add = append(add, "gunicorn=="+GunicornVersion)
	}
	if strings.HasPrefix(h.StartCmd, "uvicorn ") && !strings.Contains(deps, "uvicorn") && !strings.Contains(deps, "fastapi[standard") && !strings.Contains(deps, "fastapi[all") {
		add = append(add, "uvicorn=="+UvicornVersion)
	}
	h.AddPkgs = strings.Join(add, " ")
}

var procfileRe = regexp.MustCompile(`(?m)^web:\s*(.+?)\s*$`)

// procfileWeb returns the web command of a Procfile, if any.
func procfileWeb(p project) string {
	if m := procfileRe.FindSubmatch(p.read("Procfile")); m != nil {
		cmd := strings.TrimSpace(string(m[1]))
		if !strings.ContainsAny(cmd, "\r\n") && len(cmd) < 1000 {
			return cmd
		}
	}
	return ""
}

// Ruby

func ruby(p project, pkg *packageJSON, r *Result) {
	lock := string(p.read("Gemfile.lock"))
	h := &r.Hints
	r.AppPort = 3000
	if strings.Contains(lock, "\n    rails (") || strings.Contains(lock, "\n    railties (") || p.has("bin/rails") {
		r.Stack = Rails
		h.StartCmd = "./bin/rails server -b 0.0.0.0 -p $PORT"
		if p.has("config/database.yml") {
			h.StartCmd = "./bin/rails db:prepare && exec " + h.StartCmd
		}
		if bytes.Contains(p.read("config/routes.rb"), []byte("rails/health")) {
			r.HealthPath = "/up"
		}
		h.Entry = ""
		if strings.Contains(lock, "\n    propshaft (") || strings.Contains(lock, "\n    sprockets (") {
			h.Entry = "assets"
		}
		h.Assets = pkg != nil && pkg.Scripts["build"] != ""
	} else {
		r.Stack = Ruby
		switch {
		case strings.Contains(lock, "\n    puma ("):
			h.StartCmd = "bundle exec puma -b tcp://0.0.0.0:$PORT"
		case strings.Contains(lock, "\n    rackup ("):
			h.StartCmd = "bundle exec rackup -o 0.0.0.0 -p $PORT"
		}
		if !p.has("config.ru") {
			h.StartCmd = ""
		}
	}
	if cmd := procfileWeb(p); cmd != "" {
		h.StartCmd = cmd
	}
	if h.StartCmd == "" {
		r.Notes = append(r.Notes, "needsStartCommand")
	}
	h.Lock = p.has("Gemfile.lock")
}

// PHP

func php(p project, pkg *packageJSON, r *Result) {
	h := &r.Hints
	r.AppPort = 8080
	composer := string(p.read("composer.json"))
	if p.has("artisan") && strings.Contains(composer, "laravel/framework") {
		r.Stack = Laravel
		if bytes.Contains(p.read("bootstrap/app.php"), []byte("health:")) {
			r.HealthPath = "/up"
		}
	} else {
		r.Stack = PHP
	}
	h.DocRoot = ""
	if p.has("public/index.php") || r.Stack == Laravel {
		h.DocRoot = "public"
	}
	h.BuildTool = ""
	if composer != "" {
		h.BuildTool = "composer"
	}
	h.Assets = pkg != nil && pkg.Scripts["build"] != ""
}

// Java

func java(p project, r *Result) {
	h := &r.Hints
	r.AppPort = 8080
	var build []byte
	if b := p.read("pom.xml"); b != nil {
		h.BuildTool = "maven"
		h.Wrapper = p.has("mvnw")
		build = b
	} else {
		h.BuildTool = "gradle"
		h.Wrapper = p.has("gradlew")
		_, build = p.first("build.gradle.kts", "build.gradle")
	}
	r.Stack = Java
	if bytes.Contains(build, []byte("spring-boot")) || bytes.Contains(build, []byte("org.springframework.boot")) {
		r.Stack = Spring
		if bytes.Contains(build, []byte("spring-boot-starter-actuator")) {
			r.HealthPath = "/actuator/health"
		}
	}
}

// .NET

var (
	tfmRe      = regexp.MustCompile(`<TargetFrameworks?>\s*net(\d+)\.(\d+)`)
	assemblyRe = regexp.MustCompile(`<AssemblyName>\s*([A-Za-z0-9_.-]+)\s*</AssemblyName>`)
)

// dotnetProject returns the project file to publish: a web project at the
// root or up to two folders down, skipping tests.
func dotnetProject(p project) string {
	var found []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range p.list(dir) {
			name := e.Name()
			rel := name
			if dir != "." {
				rel = dir + "/" + name
			}
			if e.IsDir() {
				low := strings.ToLower(name)
				if depth < 2 && !strings.HasPrefix(name, ".") && low != "bin" && low != "obj" && low != "node_modules" && !strings.Contains(low, "test") {
					walk(rel, depth+1)
				}
				continue
			}
			if e.Type().IsRegular() && (strings.HasSuffix(name, ".csproj") || strings.HasSuffix(name, ".fsproj")) {
				found = append(found, rel)
			}
		}
	}
	walk(".", 0)
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	for _, f := range found {
		if bytes.Contains(p.read(f), []byte("Microsoft.NET.Sdk.Web")) {
			return f
		}
	}
	return found[0]
}

// DotnetChannels are the runtimes Hantra has pinned images for.
var DotnetChannels = []string{"8.0", "9.0", "10.0"}

func dotnet(p project, r *Result) {
	h := &r.Hints
	r.Stack = DotNet
	r.AppPort = 8080
	proj := dotnetProject(p)
	b := p.read(proj)
	h.Entry = proj
	h.Runtime = DotnetChannels[len(DotnetChannels)-1]
	if m := tfmRe.FindSubmatch(b); m != nil {
		ch := string(m[1]) + "." + string(m[2])
		major, _ := strconv.Atoi(string(m[1]))
		for _, c := range DotnetChannels {
			if c == ch {
				h.Runtime = c
			}
		}
		if major < 8 {
			h.Runtime = DotnetChannels[0]
		}
	}
	asm := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(proj), ".csproj"), ".fsproj")
	if m := assemblyRe.FindSubmatch(b); m != nil {
		asm = string(m[1])
	}
	if safeArg(asm) {
		h.StartCmd = "dotnet " + asm + ".dll"
	}
}

// Elixir

var mixAppRe = regexp.MustCompile(`app:\s*:([a-z_][a-z0-9_]*)`)

func elixir(p project, r *Result) {
	b := p.read("mix.exs")
	h := &r.Hints
	r.Stack = Elixir
	r.AppPort = 4000
	if bytes.Contains(b, []byte(":phoenix,")) || bytes.Contains(b, []byte(":phoenix ")) {
		r.Stack = Phoenix
	}
	if m := mixAppRe.FindSubmatch(b); m != nil {
		h.Entry = string(m[1])
		h.StartCmd = "/app/bin/" + h.Entry + " start"
	} else {
		r.Notes = append(r.Notes, "needsStartCommand")
	}
	h.Assets = bytes.Contains(b, []byte(`"assets.deploy"`))
}

// Go

var goMainRe = regexp.MustCompile(`(?m)^package main\s*$`)

func golang(p project, r *Result) {
	h := &r.Hints
	r.Stack = Go
	r.AppPort = 8080
	hasMain := func(dir string) bool {
		for _, e := range p.list(dir) {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
				name := e.Name()
				if dir != "." {
					name = dir + "/" + name
				}
				if goMainRe.Match(p.read(name)) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case hasMain("."):
		h.Entry = "."
	default:
		var cmds []string
		for _, e := range p.list("cmd") {
			if e.IsDir() && safeArg(e.Name()) && hasMain("cmd/"+e.Name()) {
				cmds = append(cmds, e.Name())
			}
		}
		mod := filepath.Base(modulePath(p))
		pick := ""
		for _, want := range []string{mod, "server", "api", "web", "app"} {
			for _, c := range cmds {
				if pick == "" && c == want {
					pick = c
				}
			}
		}
		if pick == "" && len(cmds) > 0 {
			pick = cmds[0]
		}
		if pick != "" {
			h.Entry = "./cmd/" + pick
		}
	}
	if h.Entry == "" {
		h.Entry = "."
		r.Notes = append(r.Notes, "needsStartCommand")
	}
	r.AppPort = orPort(envPort(p), 8080)
}

var goModRe = regexp.MustCompile(`(?m)^module\s+(\S+)`)

func modulePath(p project) string {
	if m := goModRe.FindSubmatch(p.read("go.mod")); m != nil {
		return string(m[1])
	}
	return ""
}

// Rust

var (
	cargoPkgRe = regexp.MustCompile(`(?s)\[package\][^\[]*?\bname\s*=\s*"([A-Za-z0-9_-]+)"`)
	cargoBinRe = regexp.MustCompile(`(?s)\[\[bin\]\][^\[]*?\bname\s*=\s*"([A-Za-z0-9_-]+)"`)
)

func rust(p project, r *Result) {
	b := p.read("Cargo.toml")
	h := &r.Hints
	r.Stack = Rust
	r.AppPort = orPort(envPort(p), 8080)
	bins := cargoBinRe.FindAllSubmatch(b, -1)
	switch {
	case len(bins) == 1:
		h.Entry = string(bins[0][1])
	case len(bins) == 0:
		if m := cargoPkgRe.FindSubmatch(b); m != nil {
			h.Entry = string(m[1])
			r.Name = h.Entry
		}
	}
	h.Lock = p.has("Cargo.lock")
}

// Deno

var (
	denoTaskRe  = regexp.MustCompile(`"start"\s*:`)
	denoBuildRe = regexp.MustCompile(`"build"\s*:`)
)

func deno(p project, r *Result) {
	_, b := p.first("deno.json", "deno.jsonc")
	h := &r.Hints
	r.Stack = Deno
	r.AppPort = orPort(envPort(p), 8000)
	tasks := b
	if i := bytes.Index(b, []byte(`"tasks"`)); i >= 0 {
		tasks = b[i:]
		if j := bytes.IndexByte(tasks, '}'); j > 0 {
			tasks = tasks[:j]
		}
	} else {
		tasks = nil
	}
	switch {
	case denoTaskRe.Match(tasks):
		h.StartCmd = "deno task start"
	default:
		if f, _ := p.first("main.ts", "main.js", "server.ts", "mod.ts", "src/main.ts"); f != "" {
			h.Entry = f
			h.StartCmd = "deno run --allow-net --allow-env --allow-read " + f
		} else {
			r.Notes = append(r.Notes, "needsStartCommand")
		}
	}
	r.HasBuildScript = denoBuildRe.Match(tasks)
}

// Helpers

func packageManager(p project) string {
	switch {
	case p.has("pnpm-lock.yaml"):
		return "pnpm"
	case p.has("yarn.lock"):
		return "yarn"
	case p.has("bun.lockb"), p.has("bun.lock"):
		return "bun"
	default:
		return "npm"
	}
}

var (
	standaloneRe  = regexp.MustCompile(`output\s*:\s*["'` + "`" + `]standalone["'` + "`" + `]`)
	astroServerRe = regexp.MustCompile(`output\s*:\s*["'` + "`" + `](server|hybrid)["'` + "`" + `]`)
	outDirRe      = regexp.MustCompile(`outDir\s*:\s*["'` + "`" + `]([^"'` + "`" + `]+)["'` + "`" + `]`)
	cleanOutRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
)

func nextStandalone(p project) bool {
	_, b := p.first("next.config.js", "next.config.mjs", "next.config.ts", "next.config.cjs", "next.config.mts")
	return standaloneRe.Match(b)
}

func outDir(cfg []byte, def string) string {
	if m := outDirRe.FindSubmatch(cfg); m != nil {
		d := strings.TrimSuffix(strings.TrimPrefix(string(m[1]), "./"), "/")
		if cleanOutRe.MatchString(d) && !strings.Contains(d, "..") {
			return d
		}
	}
	return def
}

func viteOutDir(p project) string {
	_, b := p.first("vite.config.ts", "vite.config.js", "vite.config.mjs", "vite.config.mts")
	return outDir(b, "dist")
}

// angularOutput reads the first project's outputPath from angular.json.
// browser reports the application builder, which writes to <out>/browser.
func angularOutput(b []byte) (out string, browser bool) {
	var cfg struct {
		Projects map[string]struct {
			Architect struct {
				Build struct {
					Builder string          `json:"builder"`
					Options json.RawMessage `json:"options"`
				} `json:"build"`
			} `json:"architect"`
		} `json:"projects"`
	}
	if json.Unmarshal(b, &cfg) != nil || len(cfg.Projects) == 0 {
		return "dist", false
	}
	names := make([]string, 0, len(cfg.Projects))
	for n := range cfg.Projects {
		names = append(names, n)
	}
	sort.Strings(names)
	name := names[0]
	build := cfg.Projects[name].Architect.Build
	browser = strings.HasSuffix(build.Builder, ":application")
	var opts struct {
		OutputPath json.RawMessage `json:"outputPath"`
	}
	_ = json.Unmarshal(build.Options, &opts)
	var s string
	var obj struct {
		Base string `json:"base"`
	}
	switch {
	case json.Unmarshal(opts.OutputPath, &s) == nil && s != "":
	case json.Unmarshal(opts.OutputPath, &obj) == nil && obj.Base != "":
		s = obj.Base
	default:
		s = "dist/" + name
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "./"), "/")
	if !cleanOutRe.MatchString(s) || strings.Contains(s, "..") {
		s = "dist"
	}
	return s, browser
}

func orPort(p, def int) int {
	if p > 0 {
		return p
	}
	return def
}

// envPort reads PORT from the project's .env files, or 0.
func envPort(p project) int {
	for _, n := range []string{".env", ".env.production", ".env.local"} {
		b := p.read(n)
		if b == nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "))
			if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "PORT" {
				if n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(v), `"'`)); err == nil && n > 0 && n < 65536 {
					return n
				}
			}
		}
	}
	return 0
}

var exposeRe = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d+)`)

func dockerfileExpose(p project) int {
	if m := exposeRe.FindSubmatch(p.read("Dockerfile")); m != nil {
		n, _ := strconv.Atoi(string(m[1]))
		if n > 0 && n < 65536 {
			return n
		}
	}
	return 0
}
