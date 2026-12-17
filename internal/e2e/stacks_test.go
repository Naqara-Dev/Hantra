//go:build e2e

// Builds and runs the Dockerfile Hantra generates for every stack. Each
// case writes a small sample app, runs the same detection Hantra runs on a
// folder, renders the files with kamal.Render, builds Dockerfile.hantra
// with the local Docker for the native platform and checks the app answers
// over HTTP.
//
//	go test -tags e2e -run TestStackBuilds -v -timeout 90m ./internal/e2e
//
// Run one case with -run 'TestStackBuilds/stacks/<name>$'. Set
// HANTRA_STACKTEST_NOCACHE=1 to build without the build cache and
// HANTRA_STACKTEST_LOGS to keep build and run logs in a folder. Everything this
// test creates in Docker is named hantra-stacktest-*; nothing else is
// touched. Base images it pulls stay in the local image store.
package e2e

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"hantra/internal/detect"
	"hantra/internal/kamal"
	"hantra/internal/templates"
)

const stPrefix = "hantra-stacktest-"

// stParallel caps concurrent builds; Docker Desktop has 8 GB here.
var stSem = make(chan struct{}, 3)

type stPrep struct {
	image  string
	mount  string // where the project folder is mounted (default /app)
	script string
}

type stCase struct {
	name    string
	variant string
	want    string // detected framework
	wantPM  string // detected package manager, when it matters
	files   map[string]string
	prep    []stPrep
	after   map[string]string // files written after prep (override)
	remove  []string          // paths removed after prep
	env     map[string]string // env the user sets in Hantra (public names become build args)
	secrets map[string]string // secret env the user sets in Hantra
	image   string            // image source
	port    int               // app port for the image source
	body    string            // substring the reply must contain
	paths   []string          // more paths that must answer 200
	absent  []string          // files that must not be in the image (needs sh)
	wait    time.Duration     // how long the app may take to answer
}

type stResult struct {
	name, variant, detected, build, http string
	buildTime                            time.Duration
}

var (
	stMu      sync.Mutex
	stResults []stResult
	stLogDir  string
)

func TestStackBuilds(t *testing.T) {
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skipf("docker not available: %v", err)
	}
	stCleanLeftovers(t)
	stLogDir = os.Getenv("HANTRA_STACKTEST_LOGS")
	if stLogDir == "" {
		d, err := os.MkdirTemp("", stPrefix+"logs-")
		if err != nil {
			t.Fatal(err)
		}
		stLogDir = d
	}
	_ = os.MkdirAll(stLogDir, 0o755)
	t.Logf("build and run logs: %s", stLogDir)

	t.Run("stacks", func(t *testing.T) {
		for _, c := range stCases() {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				stSem <- struct{}{}
				defer func() { <-stSem }()
				stRun(t, c)
			})
		}
	})

	stMu.Lock()
	defer stMu.Unlock()
	sort.Slice(stResults, func(i, j int) bool { return stResults[i].name < stResults[j].name })
	var b strings.Builder
	fmt.Fprintf(&b, "\n| case | variant | detected | build | http | build time |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, r := range stResults {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", r.name, r.variant, r.detected, r.build, r.http, r.buildTime.Round(time.Second))
	}
	t.Log(b.String())
}

func stRecord(r *stResult) {
	stMu.Lock()
	stResults = append(stResults, *r)
	stMu.Unlock()
}

func stRand() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func stDocker(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "docker", args...).CombinedOutput()
}

// stBuild runs docker build from the project folder, as Kamal does.
func stBuild(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// stCleanLeftovers removes containers and images of an earlier run that
// was killed before its cleanup ran. Only names with stPrefix are touched.
func stCleanLeftovers(t *testing.T) {
	ctx := context.Background()
	if out, err := stDocker(ctx, "ps", "-aq", "--filter", "name=^"+stPrefix); err == nil {
		for _, id := range strings.Fields(string(out)) {
			_, _ = stDocker(ctx, "rm", "-f", id)
		}
	}
	if out, err := stDocker(ctx, "images", "--format", "{{.Repository}}:{{.Tag}}"); err == nil {
		for _, ref := range strings.Fields(string(out)) {
			if strings.HasPrefix(ref, stPrefix) {
				_, _ = stDocker(ctx, "rmi", "-f", ref)
			}
		}
	}
}

func stTail(b []byte, n int) string {
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func stWriteLog(name, kind string, b []byte) string {
	p := filepath.Join(stLogDir, name+"."+kind+".log")
	_ = os.WriteFile(p, b, 0o644)
	return p
}

func stRun(t *testing.T, c stCase) {
	res := &stResult{name: c.name, variant: c.variant, detected: "-", build: "not run", http: "not run"}
	defer stRecord(res)

	dir := t.TempDir()
	writeFiles(t, dir, c.files)
	for i, p := range c.prep {
		mount := p.mount
		if mount == "" {
			mount = "/app"
		}
		name := fmt.Sprintf("%sprep-%s-%d-%s", stPrefix, c.name, i, stRand())
		t.Cleanup(func() { _, _ = stDocker(context.Background(), "rm", "-f", name) })
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		start := time.Now()
		out, err := stDocker(ctx, "run", "--rm", "--name", name, "-v", dir+":"+mount, "-w", mount, p.image, "sh", "-c", p.script)
		cancel()
		lp := stWriteLog(c.name, fmt.Sprintf("prep%d", i), out)
		if err != nil {
			res.build = "prep failed"
			t.Fatalf("prep %d (%s): %v (%s)\n%s\nlog: %s", i, p.image, err, time.Since(start).Round(time.Second), stTail(out, 40), lp)
		}
	}
	for _, rm := range c.remove {
		_ = os.RemoveAll(filepath.Join(dir, rm))
	}
	writeFiles(t, dir, c.after)

	in := kamal.Input{
		Service: "stacktest", Host: "127.0.0.1", Arch: "arm64", DockerfileMode: "generated",
		EnvClear: c.env,
	}
	for k := range c.secrets {
		in.SecretKeys = append(in.SecretKeys, k)
	}
	if c.image != "" {
		// Image projects skip detection: the user picks the image and port.
		in.Framework, in.Image, in.AppPort, in.HealthPath = detect.Image, c.image, c.port, "/"
		res.detected = detect.Image
	} else {
		r, err := detect.Detect(dir)
		if err != nil {
			t.Fatalf("detect: %v", err)
		}
		res.detected = r.Framework
		t.Logf("detected framework=%s pm=%q port=%d health=%q build=%v out=%q standalone=%v hints=%+v notes=%v",
			r.Framework, r.PackageManager, r.AppPort, r.HealthPath, r.HasBuildScript, r.OutputDir, r.NextStandalone, r.Hints, r.Notes)
		if r.Framework != c.want {
			res.build = "wrong stack"
			t.Fatalf("detected %q, want %q", r.Framework, c.want)
		}
		if c.wantPM != "" && r.PackageManager != c.wantPM {
			t.Fatalf("package manager %q, want %q", r.PackageManager, c.wantPM)
		}
		// Same defaults as AddProject and checkProject, then renderInput.
		st, _ := detect.Lookup(r.Stack)
		pm := r.PackageManager
		if !st.UsesPM {
			pm = ""
		} else if pm == "" {
			pm = "npm"
		}
		health := r.HealthPath
		if health == "" {
			health = "/"
		}
		in.Service = kamal.ServiceName(r.Name)
		in.Framework, in.PackageManager, in.AppPort, in.HealthPath = r.Stack, pm, r.AppPort, health
		in.HasBuild, in.OutputDir, in.NextStandalone, in.Hints = r.HasBuildScript, r.OutputDir, r.NextStandalone, r.Hints
	}
	files, err := kamal.Render(in)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if _, err := kamal.Write(dir, files, nil); err != nil {
		t.Fatalf("write: %v", err)
	}
	df, _ := os.ReadFile(filepath.Join(dir, kamal.PathDockerfile))
	stWriteLog(c.name, "dockerfile", df)

	// Build like Kamal: public env names are passed as build args.
	tag := stPrefix + c.name + ":" + stRand()
	t.Cleanup(func() { _, _ = stDocker(context.Background(), "rmi", "-f", tag) })
	args := []string{"build", "--progress=plain", "-f", kamal.PathDockerfile, "-t", tag}
	if os.Getenv("HANTRA_STACKTEST_NOCACHE") != "" {
		args = append(args, "--no-cache")
	}
	for k, v := range c.env {
		if kamal.IsPublicEnv(k) {
			args = append(args, "--build-arg", k+"="+v)
		}
	}
	args = append(args, ".")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	start := time.Now()
	out, err := stBuild(ctx, dir, args...)
	cancel()
	res.buildTime = time.Since(start)
	lp := stWriteLog(c.name, "build", out)
	if err != nil {
		res.build = "FAIL"
		t.Fatalf("docker build: %v\n%s\n--- Dockerfile.hantra\n%s\nlog: %s", err, stTail(out, 60), df, lp)
	}
	res.build = "ok"
	t.Logf("built %s in %s", tag, res.buildTime.Round(time.Second))
	for _, f := range c.absent {
		if out, err := stDocker(context.Background(), "run", "--rm", "--name", stPrefix+c.name+"-check-"+stRand(), "--entrypoint", "sh", tag, "-c", "test ! -e "+f); err != nil {
			res.build = "ok, leaks " + f
			t.Fatalf("%s is in the image: %v %s", f, err, out)
		}
	}

	// Run with the env Hantra passes: clear and secret env, plus PORT.
	name := stPrefix + c.name + "-" + stRand()
	t.Cleanup(func() { _, _ = stDocker(context.Background(), "rm", "-f", name) })
	runArgs := []string{"run", "-d", "--name", name, "-e", fmt.Sprintf("PORT=%d", in.AppPort), "-p", fmt.Sprintf("127.0.0.1::%d", in.AppPort)}
	for _, m := range []map[string]string{c.env, c.secrets} {
		for k, v := range m {
			runArgs = append(runArgs, "-e", k+"="+v)
		}
	}
	runArgs = append(runArgs, tag)
	if out, err := stDocker(context.Background(), runArgs...); err != nil {
		res.http = "run failed"
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	out, err = stDocker(context.Background(), "port", name, fmt.Sprintf("%d/tcp", in.AppPort))
	if err != nil {
		logs, _ := stDocker(context.Background(), "logs", name)
		lp := stWriteLog(c.name, "run", logs)
		res.http = "exited"
		t.Fatalf("docker port: %v\n%s\n--- container logs\n%s\nlog: %s", err, out, stTail(logs, 40), lp)
	}
	hostPort := strings.TrimSpace(strings.Split(strings.TrimSpace(string(out)), "\n")[0])
	wait := c.wait
	if wait == 0 {
		wait = 2 * time.Minute
	}
	paths := append([]string{in.HealthPath}, c.paths...)
	for i, p := range paths {
		want := ""
		if i == 0 {
			want = c.body
		}
		code, body, err := stWaitHTTP(name, "http://"+hostPort+p, want, wait)
		if err != nil || code != 200 {
			logs, _ := stDocker(context.Background(), "logs", name)
			lp := stWriteLog(c.name, "run", logs)
			res.http = fmt.Sprintf("%s -> %d", p, code)
			t.Fatalf("GET %s: code %d err %v\nbody: %.400s\n--- container logs\n%s\nlog: %s", p, code, err, body, stTail(logs, 40), lp)
		}
		t.Logf("GET %s -> %d (%d bytes)", p, code, len(body))
	}
	res.http = fmt.Sprintf("200 %s", strings.Join(paths, " "))
}

var stClient = &http.Client{
	Timeout: 5 * time.Second,
	// Follow redirects like a browser, but only on the same host and port:
	// a redirect to the container's own port would break behind the proxy.
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Host != via[0].URL.Host || len(via) > 5 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// stWaitHTTP polls url until it answers 200 with want in the body, the
// container stops, or the time is up. It returns the last reply.
func stWaitHTTP(container, url, want string, wait time.Duration) (int, string, error) {
	deadline := time.Now().Add(wait)
	var code int
	var body string
	var last error
	for time.Now().Before(deadline) {
		res, err := stClient.Get(url)
		if err == nil {
			b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			res.Body.Close()
			code, body, last = res.StatusCode, string(b), nil
			if code == 200 && strings.Contains(body, want) {
				return code, body, nil
			}
			if code == 200 {
				last = fmt.Errorf("body lacks %q", want)
			}
		} else {
			last = err
		}
		if out, err := stDocker(context.Background(), "inspect", "-f", "{{.State.Status}}", container); err == nil && strings.TrimSpace(string(out)) == "exited" {
			return code, body, fmt.Errorf("container exited (last: %v)", last)
		}
		time.Sleep(time.Second)
	}
	if last == nil {
		last = fmt.Errorf("status %d", code)
	}
	return code, body, fmt.Errorf("timed out after %s: %v", wait, last)
}

func stSecret(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func stB64(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

// Images used to prepare fixtures the way a real project would have them
// (lockfiles, wrappers, generated skeletons). They are the pinned images
// Hantra builds with, so nothing extra is pulled.
var (
	nodeImg     = templates.NodeImage
	bunImg      = templates.Images["bun"]
	denoImg     = templates.Images["deno"]
	pythonImg   = templates.Images["python"]
	goImg       = templates.Images["go"]
	rubyImg     = templates.Images["ruby"]
	composerImg = templates.Images["composer"]
	mavenImg    = templates.Images["maven"]
	gradleImg   = templates.Images["gradle"]
	elixirImg   = templates.Images["elixir"]
	dotnet8SDK  = templates.Dotnet["8.0"][0]
)

const corepackSetup = "npm install -g corepack@" + templates.CorepackVersion + " >/dev/null 2>&1 && corepack enable && export COREPACK_ENABLE_DOWNLOAD_PROMPT=0 && "

func npmLock() stPrep {
	return stPrep{image: nodeImg, script: "npm install --package-lock-only --ignore-scripts --no-audit --no-fund"}
}

const nodeServerJS = `const http = require('http')
const ms = require('ms')
http.createServer((req, res) => {
  res.setHeader('content-type', 'text/plain')
  res.end('node ok ' + ms(60000))
}).listen(Number(process.env.PORT) || 3000, process.env.HOST || '0.0.0.0')
`

const nextLayout = `export const metadata = { title: 'st-next' }
export default function RootLayout({ children }) {
  return <html lang="en"><body>{children}</body></html>
}
`

const nextPage = `export default function Page() {
  return <h1>next ok</h1>
}
`

const nextPkg = `{
  "name": "st-next",
  "version": "0.1.0",
  "private": true,
  "scripts": {"dev": "next dev", "build": "next build", "start": "next start"},
  "dependencies": {"next": "^16.5.3", "react": "^19.3.1", "react-dom": "^19.3.1"}
}
`

const fastapiMain = `from fastapi import FastAPI

app = FastAPI()


@app.get("/")
def root():
    return {"msg": "fastapi ok"}
`

const flaskApp = `from flask import Flask

app = Flask(__name__)


@app.get("/")
def index():
    return "flask ok"
`

const rustMain = `use std::io::{Read, Write};
use std::net::TcpListener;

fn main() {
    let port = std::env::var("PORT").unwrap_or_else(|_| "8080".into());
    let listener = TcpListener::bind(format!("0.0.0.0:{port}")).expect("bind");
    for stream in listener.incoming() {
        let Ok(mut s) = stream else { continue };
        let mut buf = [0u8; 2048];
        let _ = s.read(&mut buf);
        let body = "rust ok";
        let _ = write!(s, "HTTP/1.1 200 OK\r\ncontent-type: text/plain\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{}", body.len(), body);
    }
}
`

const javaApp = `package com.example;

import com.sun.net.httpserver.HttpServer;
import java.io.OutputStream;
import java.net.InetSocketAddress;

public class App {
    public static void main(String[] args) throws Exception {
        int port = Integer.parseInt(System.getenv().getOrDefault("PORT", "8080"));
        HttpServer server = HttpServer.create(new InetSocketAddress("0.0.0.0", port), 0);
        server.createContext("/", ex -> {
            byte[] b = "java ok".getBytes();
            ex.sendResponseHeaders(200, b.length);
            try (OutputStream os = ex.getResponseBody()) { os.write(b); }
        });
        server.start();
    }
}
`

const springApp = `package com.example.demo;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
@RestController
public class DemoApplication {
    public static void main(String[] args) {
        SpringApplication.run(DemoApplication.class, args);
    }

    @GetMapping("/")
    public String home() {
        return "spring ok";
    }
}
`

const dotnetProgram = `var builder = WebApplication.CreateBuilder(args);
var app = builder.Build();
app.MapGet("/", () => "dotnet ok");
app.Run();
`

func dotnetProj(tfm string) string {
	return `<Project Sdk="Microsoft.NET.Sdk.Web">

  <PropertyGroup>
    <TargetFramework>` + tfm + `</TargetFramework>
    <Nullable>enable</Nullable>
    <ImplicitUsings>enable</ImplicitUsings>
  </PropertyGroup>

</Project>
`
}

func stCases() []stCase {
	return []stCase{
		// Node template: npm with a lockfile, start script, no build.
		{
			name: "node-npm", variant: "npm + package-lock, start script", want: detect.Node, wantPM: "npm",
			files: map[string]string{
				"package.json": `{"name":"st-node-npm","version":"1.0.0","private":true,"scripts":{"start":"node server.js"},"dependencies":{"ms":"^2.1.3"}}`,
				"server.js":    nodeServerJS,
			},
			prep: []stPrep{npmLock()},
			body: "node ok 1m",
		},
		{
			name: "node-pnpm", variant: "pnpm + lockfile (corepack)", want: detect.Node, wantPM: "pnpm",
			files: map[string]string{
				"package.json": `{"name":"st-node-pnpm","version":"1.0.0","private":true,"scripts":{"start":"node server.js"},"dependencies":{"ms":"^2.1.3"}}`,
				"server.js":    nodeServerJS,
			},
			prep: []stPrep{{image: nodeImg, script: corepackSetup + "pnpm install --lockfile-only"}},
			body: "node ok 1m",
		},
		{
			name: "node-yarn", variant: "yarn classic + yarn.lock (corepack)", want: detect.Node, wantPM: "yarn",
			files: map[string]string{
				"package.json": `{"name":"st-node-yarn","version":"1.0.0","private":true,"scripts":{"start":"node server.js"},"dependencies":{"ms":"^2.1.3"}}`,
				"server.js":    nodeServerJS,
			},
			prep: []stPrep{{image: nodeImg, script: corepackSetup + "yarn install && rm -rf node_modules"}},
			body: "node ok 1m",
		},
		{
			name: "node-build", variant: "npm, TypeScript build script", want: detect.Node, wantPM: "npm",
			files: map[string]string{
				"package.json": `{"name":"st-node-build","version":"1.0.0","private":true,"type":"module",
  "scripts":{"build":"tsc","start":"node dist/server.js"},
  "devDependencies":{"typescript":"^5.9.3","@types/node":"^24.0.0"}}`,
				"tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","moduleResolution":"nodenext","outDir":"dist","rootDir":"src","strict":true,"types":["node"]}}`,
				"src/server.ts": `import { createServer } from 'node:http'

const port: number = Number(process.env.PORT) || 3000
createServer((_req, res) => {
  res.end('node build ok')
}).listen(port, '0.0.0.0')
`,
			},
			prep: []stPrep{npmLock()},
			body: "node build ok",
		},
		{
			name: "node-main", variant: "no start script, main field, no lockfile", want: detect.Node, wantPM: "npm",
			files: map[string]string{
				"package.json": `{"name":"st-node-main","version":"1.0.0","main":"index.js"}`,
				"index.js": `require('http').createServer((q, s) => s.end('node main ok')).listen(Number(process.env.PORT) || 3000)
`,
			},
			body: "node main ok",
		},
		// Next.js template.
		{
			name: "nextjs-standalone", variant: "output: standalone", want: detect.NextJS, wantPM: "npm",
			files: map[string]string{
				"package.json":   nextPkg,
				"next.config.js": "/** @type {import('next').NextConfig} */\nmodule.exports = { output: 'standalone' }\n",
				"app/layout.js":  nextLayout,
				"app/page.js":    nextPage,
			},
			prep: []stPrep{npmLock()},
			body: "next ok",
		},
		{
			name: "nextjs-start", variant: "no standalone (next start)", want: detect.NextJS, wantPM: "npm",
			files: map[string]string{
				"package.json":      nextPkg,
				"next.config.js":    "/** @type {import('next').NextConfig} */\nmodule.exports = {}\n",
				"app/layout.js":     nextLayout,
				"app/page.js":       nextPage,
				"public/robots.txt": "User-agent: *\n",
			},
			prep:  []stPrep{npmLock()},
			body:  "next ok",
			paths: []string{"/robots.txt"},
		},
		// Vite template (static build served by nginx-unprivileged).
		{
			name: "vite-npm", variant: "SPA, npm, VITE_ build arg", want: detect.Vite, wantPM: "npm",
			files: map[string]string{
				"package.json": `{"name":"st-vite","private":true,"version":"0.0.0","type":"module","scripts":{"dev":"vite","build":"vite build","preview":"vite preview"},"devDependencies":{"vite":"^8.4.4"}}`,
				"index.html": `<!doctype html>
<html lang="en">
  <head><meta charset="UTF-8" /><title>%VITE_GREETING%</title></head>
  <body><div id="app"></div><script type="module" src="/src/main.js"></script></body>
</html>
`,
				"src/main.js": "document.querySelector('#app').textContent = 'vite ok ' + import.meta.env.VITE_GREETING\n",
			},
			prep:  []stPrep{npmLock()},
			env:   map[string]string{"VITE_GREETING": "hello-from-build-arg"},
			body:  "hello-from-build-arg",
			paths: []string{"/some/client/route"},
		},
		{
			name: "vite-bun", variant: "SPA, bun.lock as package manager", want: detect.Vite, wantPM: "bun",
			files: map[string]string{
				"package.json": `{"name":"st-vite-bun","private":true,"version":"0.0.0","type":"module","scripts":{"dev":"vite","build":"vite build"},"devDependencies":{"vite":"^8.4.4"}}`,
				"index.html":   "<!doctype html>\n<html><head><title>vite bun ok</title></head><body><div id=\"app\"></div><script type=\"module\" src=\"/main.js\"></script></body></html>\n",
				"main.js":      "document.querySelector('#app').textContent = 'hi'\n",
			},
			prep: []stPrep{{image: bunImg, script: "bun install && rm -rf node_modules"}},
			body: "vite bun ok",
		},
		{
			name: "astro-static", variant: "non-SPA static build (vite template)", want: detect.Astro, wantPM: "npm",
			files: map[string]string{
				"package.json":          `{"name":"st-astro","type":"module","version":"0.0.1","scripts":{"dev":"astro dev","build":"astro build"},"dependencies":{"astro":"^7.5.2"}}`,
				"astro.config.mjs":      "import { defineConfig } from 'astro/config';\n\nexport default defineConfig({});\n",
				"src/pages/index.astro": "---\nconst title = 'astro ok';\n---\n<html><body><h1>{title}</h1></body></html>\n",
				"src/pages/about.astro": "<html><body><h1>about</h1></body></html>\n",
			},
			prep:  []stPrep{npmLock()},
			body:  "astro ok",
			paths: []string{"/about"},
		},
		// Node SSR frameworks: node template with the start command
		// detection picks.
		{
			name: "astro-ssr", variant: "output: server + @astrojs/node standalone", want: detect.AstroSSR, wantPM: "npm",
			files: map[string]string{
				"package.json": `{"name":"st-astro-ssr","type":"module","version":"0.0.1","scripts":{"dev":"astro dev","build":"astro build"},"dependencies":{"astro":"^7.5.2","@astrojs/node":"^11.2.1"}}`,
				"astro.config.mjs": `import { defineConfig } from 'astro/config';
import node from '@astrojs/node';

export default defineConfig({
  output: 'server',
  adapter: node({ mode: 'standalone' }),
});
`,
				"src/pages/index.astro": "---\nconst now = new Date().getFullYear();\n---\n<html><body><h1>astro ssr ok {now}</h1></body></html>\n",
			},
			prep: []stPrep{npmLock()},
			body: "astro ssr ok",
		},
		{
			name: "sveltekit-node", variant: "sv create minimal + adapter-node", want: detect.SvelteKit, wantPM: "npm",
			prep: []stPrep{{image: nodeImg, script: "npx -y sv@1.10.1 create . --template minimal --types ts --add sveltekit-adapter=adapter:node --no-install --no-dir-check --no-download-check && npm install --package-lock-only --ignore-scripts --no-audit --no-fund"}},
			body: "SvelteKit",
		},
		{
			name: "sveltekit-static", variant: "sv create minimal + adapter-static (vite template)", want: detect.SvelteKitStatic, wantPM: "npm",
			prep: []stPrep{{image: nodeImg, script: "npx -y sv@1.10.1 create . --template minimal --types ts --add sveltekit-adapter=adapter:static --no-install --no-dir-check --no-download-check && " +
				"printf 'export const prerender = true;\\n' > src/routes/+layout.ts && npm install --package-lock-only --ignore-scripts --no-audit --no-fund"}},
			body: "SvelteKit",
		},
		{
			name: "nuxt", variant: "official nuxt/starter v4", want: detect.Nuxt, wantPM: "npm",
			prep: []stPrep{{image: nodeImg, script: "wget -qO- https://codeload.github.com/nuxt/starter/tar.gz/refs/heads/v4 | tar xz --strip-components=1 && npm install --package-lock-only --ignore-scripts --no-audit --no-fund"}},
			body: "Nuxt",
		},
		{
			name: "nestjs", variant: "official nestjs/typescript-starter (ESM, nest build)", want: detect.NestJS,
			prep: []stPrep{{image: nodeImg, script: "wget -qO- https://codeload.github.com/nestjs/typescript-starter/tar.gz/refs/heads/master | tar xz --strip-components=1"}},
			body: "Hello World",
		},
		// Static template.
		{
			name: "static", variant: "plain HTML", want: detect.Static,
			files: map[string]string{
				"index.html": "<!doctype html><title>static ok</title><link rel=stylesheet href=style.css><a href=about>about</a>\n",
				"about.html": "<!doctype html><title>about</title>\n",
				"style.css":  "body{font-family:sans-serif}\n",
			},
			body:  "static ok",
			paths: []string{"/about", "/style.css"},
		},
		// Bun template.
		{
			name: "bun-init", variant: "bun init layout: bun.lock, @types/bun, no scripts", want: detect.Bun,
			files: map[string]string{
				"package.json":  `{"name":"st-bun","module":"index.ts","type":"module","private":true,"devDependencies":{"@types/bun":"latest"}}`,
				"index.ts":      "const server = Bun.serve({ port: Number(process.env.PORT ?? 3000), fetch: () => new Response('bun ok') })\nconsole.log('listening on', server.port)\n",
				"tsconfig.json": `{"compilerOptions":{"lib":["ESNext"],"module":"Preserve","moduleResolution":"bundler","noEmit":true,"strict":true}}`,
			},
			prep: []stPrep{{image: bunImg, script: "bun install && rm -rf node_modules"}},
			body: "bun ok",
		},
		{
			name: "bun-start", variant: "start script with bun, no lockfile", want: detect.Bun,
			files: map[string]string{
				"package.json": `{"name":"st-bun-start","private":true,"scripts":{"start":"bun run server.ts"}}`,
				"server.ts":    "Bun.serve({ port: Number(process.env.PORT ?? 3000), fetch: () => new Response('bun start ok') })\n",
			},
			body: "bun start ok",
		},
		// Deno template.
		{
			name: "deno-task", variant: "deno.json start task, jsr import, deno.lock", want: detect.Deno,
			files: map[string]string{
				"deno.json": `{
  "tasks": {"start": "deno run --allow-net --allow-env main.ts"},
  "imports": {"@std/path": "jsr:@std/path@^1"}
}
`,
				"main.ts": "import { join } from '@std/path'\n\nDeno.serve({ port: Number(Deno.env.get('PORT') ?? 8000) }, () => new Response('deno ok ' + join('a', 'b')))\n",
			},
			prep: []stPrep{{image: denoImg, script: "deno install"}},
			body: "deno ok a/b",
		},
		{
			name: "deno-main", variant: "main.ts, no tasks", want: detect.Deno,
			files: map[string]string{
				"deno.json": `{"compilerOptions":{"strict":true}}`,
				"main.ts":   "Deno.serve({ port: Number(Deno.env.get('PORT') ?? 8000) }, () => new Response('deno main ok'))\n",
			},
			body: "deno main ok",
		},
		// Python template.
		{
			name: "python-fastapi-pip", variant: "pip requirements.txt, uvicorn added", want: detect.FastAPI,
			files: map[string]string{"requirements.txt": "fastapi\n", "main.py": fastapiMain},
			body:  "fastapi ok",
		},
		{
			name: "python-flask-pip", variant: "pip requirements.txt, gunicorn added", want: detect.Flask,
			files: map[string]string{"requirements.txt": "Flask>=3.0\n", "app.py": flaskApp},
			body:  "flask ok",
		},
		{
			name: "python-django-pip", variant: "django-admin startproject, pip", want: detect.Django,
			files: map[string]string{"requirements.txt": "Django>=5.2\n"},
			prep:  []stPrep{{image: pythonImg, script: "pip install -q --root-user-action=ignore django && django-admin startproject mysite ."}},
			body:  "Django",
		},
		{
			name: "python-plain", variant: "stdlib server, no dependency file", want: detect.Python,
			files: map[string]string{"main.py": `import os
from http.server import BaseHTTPRequestHandler, HTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = b"python ok"
        self.send_response(200)
        self.send_header("content-length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


HTTPServer(("0.0.0.0", int(os.environ.get("PORT", "8000"))), Handler).serve_forever()
`},
			body: "python ok",
		},
		{
			name: "python-fastapi-uv", variant: "uv init layout: uv.lock, .python-version 3.13", want: detect.FastAPI,
			files: map[string]string{
				"pyproject.toml": `[project]
name = "st-uv"
version = "0.1.0"
description = "Add your description here"
readme = "README.md"
requires-python = ">=3.13"
dependencies = [
    "fastapi>=0.115",
    "uvicorn>=0.30",
]
`,
				".python-version": "3.13\n",
				"README.md":       "",
				"main.py":         fastapiMain,
			},
			prep: []stPrep{{image: pythonImg, script: "pip install -q --root-user-action=ignore uv==" + templates.PyTools["uv"] + " && uv lock"}},
			body: "fastapi ok",
		},
		{
			name: "python-flask-poetry", variant: "poetry.lock, package-mode false", want: detect.Flask,
			files: map[string]string{
				"pyproject.toml": `[project]
name = "st-poetry"
version = "0.1.0"
requires-python = ">=3.12"
dependencies = ["flask (>=3.1,<4.0)"]

[tool.poetry]
package-mode = false
`,
				"app.py": flaskApp,
			},
			prep: []stPrep{{image: pythonImg, script: "pip install -q --root-user-action=ignore poetry==" + templates.PyTools["poetry"] + " && poetry lock"}},
			body: "flask ok",
		},
		{
			name: "python-fastapi-pipenv", variant: "Pipfile.lock", want: detect.FastAPI,
			files: map[string]string{
				"Pipfile": `[[source]]
url = "https://pypi.org/simple"
verify_ssl = true
name = "pypi"

[packages]
fastapi = "*"

[dev-packages]

[requires]
python_version = "3.14"
`,
				"main.py": fastapiMain,
			},
			prep: []stPrep{{image: pythonImg, script: "pip install -q --root-user-action=ignore pipenv==" + templates.PyTools["pipenv"] + " && pipenv lock"}},
			body: "fastapi ok",
		},
		{
			name: "python-flask-pyproject", variant: "pyproject.toml without lockfile", want: detect.Flask,
			files: map[string]string{
				"pyproject.toml": "[project]\nname = \"st-pyproject\"\nversion = \"0.1.0\"\nrequires-python = \">=3.11\"\ndependencies = [\"flask>=3\"]\n",
				"app.py":         flaskApp,
			},
			body: "flask ok",
		},
		// Go template.
		{
			name: "go-root", variant: "main package at the root, no deps", want: detect.Go,
			files: map[string]string{
				"go.mod": "module example.com/hello\n\ngo 1.24\n",
				"main.go": `package main

import (
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("go ok")) })
	http.ListenAndServe(":"+port, nil)
}
`,
			},
			body: "go ok",
		},
		{
			name: "go-cmd", variant: "cmd/server layout, chi dependency, go.sum", want: detect.Go,
			files: map[string]string{
				"go.mod": "module example.com/shop\n\ngo 1.24\n\nrequire github.com/go-chi/chi/v5 v5.2.2\n",
				"cmd/server/main.go": `package main

import (
	"net/http"
	"os"

	"example.com/shop/internal/greet"
	"github.com/go-chi/chi/v5"
)

func main() {
	r := chi.NewRouter()
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(greet.Hello())) })
	http.ListenAndServe(":"+os.Getenv("PORT"), r)
}
`,
				"internal/greet/greet.go": "package greet\n\nfunc Hello() string { return \"go cmd ok\" }\n",
			},
			prep: []stPrep{{image: goImg, script: "go mod tidy"}},
			body: "go cmd ok",
		},
		// Rust template.
		{
			name: "rust-crate", variant: "single crate, Cargo.lock (--locked)", want: detect.Rust,
			files: map[string]string{
				"Cargo.toml":  "[package]\nname = \"hello\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\n",
				"Cargo.lock":  "# This file is automatically @generated by Cargo.\n# It is not intended for manual editing.\nversion = 4\n\n[[package]]\nname = \"hello\"\nversion = \"0.1.0\"\n",
				"src/main.rs": rustMain,
			},
			body: "rust ok",
		},
		{
			name: "rust-workspace", variant: "workspace, binary found after build", want: detect.Rust,
			files: map[string]string{
				"Cargo.toml":      "[workspace]\nmembers = [\"api\"]\nresolver = \"2\"\n",
				"api/Cargo.toml":  "[package]\nname = \"api\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
				"api/src/main.rs": rustMain,
			},
			body: "rust ok",
		},
		// PHP template (FrankenPHP).
		{
			name: "php-plain", variant: "index.php at the root", want: detect.PHP,
			files: map[string]string{"index.php": "<?php\necho 'php ok ' . PHP_VERSION;\n"},
			body:  "php ok",
		},
		{
			name: "php-composer", variant: "composer.json + lock + vendor, public/ docroot", want: detect.PHP,
			files: map[string]string{
				"composer.json":    `{"name":"acme/st-php","type":"project","require":{"php":">=8.2","psr/log":"^3.0"},"autoload":{"psr-4":{"App\\":"src/"}}}`,
				"src/Greeter.php":  "<?php\nnamespace App;\n\nfinal class Greeter { public static function hello(): string { return 'composer ok'; } }\n",
				"public/index.php": "<?php\nrequire __DIR__ . '/../vendor/autoload.php';\necho App\\Greeter::hello() . (interface_exists(Psr\\Log\\LoggerInterface::class) ? ' psr' : ' nopsr');\n",
			},
			prep: []stPrep{{image: composerImg, script: "composer install --no-interaction --no-progress"}},
			body: "composer ok psr",
		},
		{
			name: "laravel", variant: "composer create-project laravel/laravel (Vite assets)", want: detect.Laravel,
			prep:    []stPrep{{image: composerImg, script: "composer create-project laravel/laravel . --prefer-dist --no-interaction --no-progress"}},
			env:     map[string]string{"LOG_CHANNEL": "stderr"},
			secrets: map[string]string{"APP_KEY": "base64:" + stB64(32)},
			paths:   []string{"/"},
			wait:    3 * time.Minute,
		},
		// Ruby template.
		{
			name: "ruby-sinatra", variant: "Sinatra + puma, Gemfile.lock", want: detect.Ruby,
			files: map[string]string{
				"Gemfile":   "source \"https://rubygems.org\"\n\ngem \"sinatra\", \"~> 4.1\"\ngem \"puma\", \"~> 7.0\"\n",
				"app.rb":    "require \"sinatra/base\"\n\nclass App < Sinatra::Base\n  get \"/\" do\n    \"sinatra ok\"\n  end\nend\n",
				"config.ru": "require_relative \"app\"\nrun App\n",
			},
			prep: []stPrep{{image: rubyImg, script: "bundle lock"}},
			body: "sinatra ok",
		},
		{
			name: "ruby-rack", variant: "plain Rack + rackup/webrick, Gemfile.lock", want: detect.Ruby,
			files: map[string]string{
				"Gemfile":   "source \"https://rubygems.org\"\n\ngem \"rack\"\ngem \"rackup\"\ngem \"webrick\"\n",
				"config.ru": "run ->(env) { [200, { \"content-type\" => \"text/plain\" }, [\"rack ok\"]] }\n",
			},
			prep: []stPrep{{image: rubyImg, script: "bundle lock"}},
			body: "rack ok",
		},
		{
			name: "rails", variant: "rails new --minimal (sqlite, propshaft)", want: detect.Rails,
			prep: []stPrep{{image: rubyImg, mount: "/work/shop", script: "set -e; apt-get update -qq && apt-get install -y -qq --no-install-recommends build-essential libyaml-dev git >/dev/null; " +
				"gem install rails -v 8.1.4.1 --no-document >/dev/null; cd /work && rails new shop --minimal --skip-git --skip-docker --skip-kamal --skip-bundle && cd shop && bundle lock"}},
			remove: []string{"Dockerfile", ".dockerignore"},
			absent: []string{"/app/config/master.key"},
			// --minimal leaves the production database path commented
			// out, so the user sets one, like any Rails deploy needs.
			env:     map[string]string{"DATABASE_URL": "sqlite3:storage/production.sqlite3"},
			secrets: map[string]string{"SECRET_KEY_BASE": stSecret(64)},
			wait:    3 * time.Minute,
		},
		// Java template.
		{
			name: "spring-maven-wrapper", variant: "Spring Boot, mvnw, actuator", want: detect.Spring,
			files: map[string]string{
				"pom.xml": `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
         xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
  <modelVersion>4.0.0</modelVersion>
  <parent>
    <groupId>org.springframework.boot</groupId>
    <artifactId>spring-boot-starter-parent</artifactId>
    <version>4.2.1</version>
    <relativePath/>
  </parent>
  <groupId>com.example</groupId>
  <artifactId>demo</artifactId>
  <version>0.0.1-SNAPSHOT</version>
  <properties>
    <java.version>21</java.version>
  </properties>
  <dependencies>
    <dependency>
      <groupId>org.springframework.boot</groupId>
      <artifactId>spring-boot-starter-webmvc</artifactId>
    </dependency>
    <dependency>
      <groupId>org.springframework.boot</groupId>
      <artifactId>spring-boot-starter-actuator</artifactId>
    </dependency>
  </dependencies>
  <build>
    <plugins>
      <plugin>
        <groupId>org.springframework.boot</groupId>
        <artifactId>spring-boot-maven-plugin</artifactId>
      </plugin>
    </plugins>
  </build>
</project>
`,
				"src/main/java/com/example/demo/DemoApplication.java": springApp,
			},
			prep: []stPrep{{image: mavenImg, script: "mvn -q -N org.apache.maven.plugins:maven-wrapper-plugin:3.3.4:wrapper"}},
			body: "UP",
			wait: 3 * time.Minute,
		},
		{
			name: "spring-gradle", variant: "Spring Boot, Gradle without wrapper", want: detect.Spring,
			files: map[string]string{
				"settings.gradle": "rootProject.name = 'demo'\n",
				"build.gradle": `plugins {
	id 'java'
	id 'org.springframework.boot' version '4.2.1'
	id 'io.spring.dependency-management' version '1.1.7'
}

group = 'com.example'
version = '0.0.1-SNAPSHOT'

java {
	toolchain {
		languageVersion = JavaLanguageVersion.of(21)
	}
}

repositories {
	mavenCentral()
}

dependencies {
	implementation 'org.springframework.boot:spring-boot-starter-webmvc'
}
`,
				"src/main/java/com/example/demo/DemoApplication.java": springApp,
			},
			body: "spring ok",
			wait: 3 * time.Minute,
		},
		{
			name: "java-maven", variant: "plain Java, Maven without wrapper", want: detect.Java,
			files: map[string]string{
				"pom.xml": `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>com.example</groupId>
  <artifactId>plain</artifactId>
  <version>1.0.0</version>
  <packaging>jar</packaging>
  <properties>
    <maven.compiler.release>21</maven.compiler.release>
    <project.build.sourceEncoding>UTF-8</project.build.sourceEncoding>
  </properties>
  <build>
    <plugins>
      <plugin>
        <groupId>org.apache.maven.plugins</groupId>
        <artifactId>maven-jar-plugin</artifactId>
        <version>3.4.2</version>
        <configuration>
          <archive><manifest><mainClass>com.example.App</mainClass></manifest></archive>
        </configuration>
      </plugin>
    </plugins>
  </build>
</project>
`,
				"src/main/java/com/example/App.java": javaApp,
			},
			body: "java ok",
		},
		{
			name: "java-gradle-wrapper", variant: "plain Java, gradlew", want: detect.Java,
			files: map[string]string{
				"settings.gradle": "rootProject.name = 'plain'\n",
				"build.gradle": `plugins {
    id 'java'
}

java {
    toolchain {
        languageVersion = JavaLanguageVersion.of(21)
    }
}

jar {
    manifest {
        attributes 'Main-Class': 'com.example.App'
    }
}
`,
				"src/main/java/com/example/App.java": javaApp,
			},
			prep: []stPrep{{image: gradleImg, script: "gradle wrapper --no-daemon -q"}},
			body: "java ok",
		},
		// .NET template.
		{
			name: "dotnet-10", variant: "net10.0 minimal API at the root", want: detect.DotNet,
			files: map[string]string{"App.csproj": dotnetProj("net10.0"), "Program.cs": dotnetProgram},
			body:  "dotnet ok",
		},
		{
			name: "dotnet-8", variant: "net8.0 in src/Api, with bin/obj from a local build", want: detect.DotNet,
			files: map[string]string{"src/Api/Api.csproj": dotnetProj("net8.0"), "src/Api/Program.cs": dotnetProgram},
			prep:  []stPrep{{image: dotnet8SDK, mount: "/home/dev/shop", script: "dotnet build src/Api/Api.csproj"}},
			body:  "dotnet ok",
		},
		// Elixir template.
		{
			name: "elixir-bandit", variant: "plain Mix app with Bandit + Plug", want: detect.Elixir,
			files: map[string]string{
				"mix.exs": `defmodule Hello.MixProject do
  use Mix.Project

  def project do
    [app: :hello, version: "0.1.0", elixir: "~> 1.17", start_permanent: Mix.env() == :prod, deps: deps()]
  end

  def application do
    [extra_applications: [:logger], mod: {Hello.Application, []}]
  end

  defp deps do
    [{:bandit, "~> 1.6"}]
  end
end
`,
				"lib/hello/application.ex": `defmodule Hello.Application do
  use Application

  @impl true
  def start(_type, _args) do
    port = String.to_integer(System.get_env("PORT") || "4000")
    children = [{Bandit, plug: Hello.Router, port: port}]
    Supervisor.start_link(children, strategy: :one_for_one, name: Hello.Supervisor)
  end
end
`,
				"lib/hello/router.ex": `defmodule Hello.Router do
  use Plug.Router

  plug :match
  plug :dispatch

  get "/" do
    send_resp(conn, 200, "elixir ok")
  end

  match _ do
    send_resp(conn, 404, "not found")
  end
end
`,
			},
			body: "elixir ok",
			wait: 3 * time.Minute,
		},
		{
			name: "phoenix", variant: "mix phx.new --no-ecto (esbuild + tailwind assets)", want: detect.Phoenix,
			prep: []stPrep{{image: elixirImg, mount: "/work/hello", script: "set -e; apt-get update -qq && apt-get install -y -qq --no-install-recommends git >/dev/null; " +
				"mix local.hex --force >/dev/null && mix local.rebar --force >/dev/null && mix archive.install hex phx_new 1.8.19 --force >/dev/null && " +
				"cd /work && yes | mix phx.new hello --no-ecto --no-mailer --no-dashboard --no-gettext --no-install && cd hello && mix deps.get"}},
			secrets: map[string]string{"SECRET_KEY_BASE": stSecret(64)},
			body:    "Phoenix",
			wait:    3 * time.Minute,
		},
		// Image template.
		{
			name: "image", variant: "prebuilt image (traefik/whoami)", want: detect.Image,
			image: "traefik/whoami:v1.11.0", port: 80,
			body: "Hostname",
		},
	}
}
