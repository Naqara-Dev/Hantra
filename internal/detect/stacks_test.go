package detect

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type files map[string]string

func write(t *testing.T, fs files) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range fs {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func pkg(deps string, scripts string) string {
	return `{"name":"app","scripts":{` + scripts + `},"dependencies":{` + deps + `}}`
}

func TestStacks(t *testing.T) {
	cases := []struct {
		name  string
		fs    files
		stack string
		port  int
		pm    string
		check func(t *testing.T, r *Result)
	}{
		{"next", files{"package.json": pkg(`"next":"16.0.0"`, `"build":"next build"`)}, NextJS, 3000, "npm", nil},
		{"nuxt", files{"package.json": pkg(`"nuxt":"4.0.0"`, `"build":"nuxt build"`), "pnpm-lock.yaml": ""}, Nuxt, 3000, "pnpm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node .output/server/index.mjs")
		}},
		{"sveltekit node", files{"package.json": pkg(`"@sveltejs/kit":"2.0.0","@sveltejs/adapter-node":"5.0.0"`, `"build":"vite build"`),
			"svelte.config.js": "import adapter from '@sveltejs/adapter-node'"}, SvelteKit, 3000, "npm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node build")
			if len(r.Notes) != 0 {
				t.Fatal(r.Notes)
			}
		}},
		{"sveltekit auto", files{"package.json": pkg(`"@sveltejs/kit":"2.0.0"`, ``), "svelte.config.js": "import adapter from '@sveltejs/adapter-auto'"}, SvelteKit, 3000, "npm", func(t *testing.T, r *Result) {
			if !slices.Contains(r.Notes, "needsAdapterNode") {
				t.Fatal(r.Notes)
			}
		}},
		{"sveltekit static", files{"package.json": pkg(`"@sveltejs/kit":"2.0.0"`, ``), "svelte.config.js": "import adapter from '@sveltejs/adapter-static'"}, SvelteKitStatic, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "build")
		}},
		{"sveltekit 3 node", files{"package.json": pkg(`"@sveltejs/kit":"3.2.0","@sveltejs/adapter-node":"6.0.2"`, `"build":"vite build"`),
			"vite.config.ts": "import adapter from '@sveltejs/adapter-node';\nexport default defineConfig({ plugins: [sveltekit({ adapter: adapter() })] });"}, SvelteKit, 3000, "npm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node build")
			if len(r.Notes) != 0 {
				t.Fatal(r.Notes)
			}
		}},
		{"sveltekit 3 static", files{"package.json": pkg(`"@sveltejs/kit":"3.2.0","@sveltejs/adapter-static":"4.0.0"`, `"build":"vite build"`),
			"vite.config.ts": "import adapter from '@sveltejs/adapter-static';\nexport default defineConfig({ plugins: [sveltekit({ adapter: adapter() })] });"}, SvelteKitStatic, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "build")
		}},
		{"astro static", files{"package.json": pkg(`"astro":"5.0.0"`, `"build":"astro build"`), "astro.config.mjs": "export default {}"}, Astro, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "dist")
		}},
		{"astro outdir", files{"package.json": pkg(`"astro":"5.0.0"`, ``), "astro.config.mjs": "export default { outDir: './public_html/' }"}, Astro, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "public_html")
		}},
		{"astro outdir escape", files{"package.json": pkg(`"astro":"5.0.0"`, ``), "astro.config.mjs": "export default { outDir: '../../etc' }"}, Astro, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "dist")
		}},
		{"astro ssr", files{"package.json": pkg(`"astro":"5.0.0","@astrojs/node":"9.0.0"`, ``), "astro.config.mjs": "output: 'server'"}, AstroSSR, 4321, "npm", nil},
		{"astro ssr no adapter", files{"package.json": pkg(`"astro":"5.0.0"`, ``), "astro.config.ts": "output: \"server\""}, AstroSSR, 4321, "npm", func(t *testing.T, r *Result) {
			if !slices.Contains(r.Notes, "needsAstroNode") {
				t.Fatal(r.Notes)
			}
		}},
		{"remix", files{"package.json": pkg(`"@remix-run/node":"2.0.0"`, `"start":"remix-serve ./build/index.js"`)}, Remix, 3000, "npm", nil},
		{"react router", files{"package.json": pkg(`"@react-router/dev":"7.0.0"`, ``), "yarn.lock": ""}, Remix, 3000, "yarn", nil},
		{"solidstart", files{"package.json": pkg(`"@solidjs/start":"1.0.0"`, ``)}, SolidStart, 3000, "npm", nil},
		{"nestjs", files{"package.json": pkg(`"@nestjs/core":"11.0.0"`, `"build":"nest build","start":"nest start"`)}, NestJS, 3000, "npm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node dist/main")
		}},
		{"angular", files{"package.json": pkg(`"@angular/core":"20.0.0"`, `"build":"ng build"`),
			"angular.json": `{"projects":{"shop":{"architect":{"build":{"builder":"@angular/build:application","options":{"outputPath":"dist/shop"}}}}}}`}, Angular, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "dist/shop/browser")
			if !r.Hints.SPA {
				t.Fatal("spa")
			}
		}},
		{"angular legacy", files{"package.json": pkg(`"@angular/core":"15.0.0"`, ``),
			"angular.json": `{"projects":{"a":{"architect":{"build":{"builder":"@angular-devkit/build-angular:browser","options":{"outputPath":"dist/a"}}}}}}`}, Angular, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "dist/a")
		}},
		{"angular ssr", files{"package.json": pkg(`"@angular/core":"20.0.0","@angular/ssr":"20.0.0"`, ``),
			"angular.json": `{"projects":{"web":{"architect":{"build":{"builder":"@angular/build:application","options":{"outputPath":{"base":"dist/web"}}}}}}}`}, AngularSSR, 4000, "npm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node dist/web/server/server.mjs")
		}},
		{"cra", files{"package.json": pkg(`"react-scripts":"5.0.1"`, `"build":"react-scripts build"`)}, CRA, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "build")
		}},
		{"gatsby", files{"package.json": pkg(`"gatsby":"5.0.0"`, ``)}, Gatsby, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "public")
		}},
		{"docusaurus", files{"package.json": pkg(`"@docusaurus/core":"3.0.0"`, ``)}, Docusaurus, StaticPort, "npm", nil},
		{"vite", files{"package.json": pkg(`"vite":"7.0.0"`, `"build":"vite build"`), "vite.config.ts": "build: { outDir: 'out' }"}, Vite, StaticPort, "npm", func(t *testing.T, r *Result) {
			want(t, r.OutputDir, "out")
		}},
		{"bun server", files{"package.json": pkg(`"elysia":"1.0.0"`, `"start":"bun run src/index.ts"`), "bun.lock": ""}, Bun, 3000, "", nil},
		{"bun no start", files{"package.json": `{"devDependencies":{"@types/bun":"1.0.0"}}`, "bun.lock": "", "index.ts": "Bun.serve({})"}, Bun, 3000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "bun run index.ts")
		}},
		{"bun start no lock", files{"package.json": pkg(``, `"start":"bun run index.ts"`)}, Bun, 3000, "", nil},
		{"node main", files{"package.json": `{"main":"server.js"}`}, Node, 3000, "npm", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "node server.js")
		}},
		{"node main unsafe", files{"package.json": `{"main":"x.js; rm -rf /"}`, "index.html": ""}, Static, StaticPort, "", nil},
		{"node env port", files{"package.json": pkg(`"express":"5.0.0"`, ``), ".env": "export PORT=\"4100\""}, Node, 4100, "npm", nil},
		{"deno task", files{"deno.json": `{"tasks":{"start":"deno run -A main.ts","build":"deno run -A build.ts"}}`}, Deno, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "deno task start")
			if !r.HasBuildScript {
				t.Fatal("build task")
			}
		}},
		{"deno main", files{"deno.jsonc": `{ // c
 "imports": {} }`, "main.ts": ""}, Deno, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "deno run --allow-net --allow-env --allow-read main.ts")
		}},
		{"django", files{"manage.py": `os.environ.setdefault("DJANGO_SETTINGS_MODULE", "mysite.settings")`, "requirements.txt": "Django==5.2\n"}, Django, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "gunicorn mysite.wsgi:application --bind 0.0.0.0:$PORT --workers 2")
			want(t, r.Hints.BuildTool, "pip")
			want(t, r.Hints.AddPkgs, "gunicorn=="+GunicornVersion)
		}},
		{"django wsgi dir", files{"manage.py": "", "pyproject.toml": "dependencies = [\"django>=5\", \"gunicorn\"]", "uv.lock": "", "core/wsgi.py": ""}, Django, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "core")
			want(t, r.Hints.BuildTool, "uv")
			want(t, r.Hints.AddPkgs, "")
		}},
		{"fastapi", files{"requirements.txt": "fastapi\n", "app/main.py": "from fastapi import FastAPI\napp = FastAPI()\n"}, FastAPI, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "uvicorn app.main:app --host 0.0.0.0 --port $PORT --proxy-headers")
			want(t, r.Hints.AddPkgs, "uvicorn=="+UvicornVersion)
		}},
		{"fastapi src standard", files{"pyproject.toml": `dependencies = ["fastapi[standard]"]`, "poetry.lock": "", "src/main.py": "api: FastAPI = FastAPI(title='x')\n"}, FastAPI, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "uvicorn main:api --host 0.0.0.0 --port $PORT --proxy-headers --app-dir src")
			want(t, r.Hints.BuildTool, "poetry")
			want(t, r.Hints.AddPkgs, "")
		}},
		{"flask", files{"Pipfile": "[packages]\nflask = \"*\"\n", "Pipfile.lock": "{}", "app.py": "from flask import Flask\nserver = Flask(__name__)\n"}, Flask, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "gunicorn 'app:server' --bind 0.0.0.0:$PORT --workers 2")
			want(t, r.Hints.BuildTool, "pipenv")
		}},
		{"flask factory", files{"requirements.txt": "flask\ngunicorn\n", "app/__init__.py": "def create_app():\n    pass\n"}, Flask, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "app:create_app()")
		}},
		{"python procfile", files{"requirements.txt": "aiohttp\n", "Procfile": "release: python migrate.py\nweb: python -m server --port $PORT\n"}, Python, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "python -m server --port $PORT")
		}},
		{"python no entry", files{"pyproject.toml": "[project]\nname='x'"}, Python, 8000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.BuildTool, "pyproject")
			if !slices.Contains(r.Notes, "needsStartCommand") {
				t.Fatal(r.Notes)
			}
		}},
		{"go root", files{"go.mod": "module example.com/api\n", "main.go": "package main\n"}, Go, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, ".")
		}},
		{"go cmd", files{"go.mod": "module github.com/acme/shop\n", "cmd/worker/main.go": "package main\n", "cmd/shop/main.go": "package main\n", "lib.go": "package shop\n"}, Go, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "./cmd/shop")
		}},
		{"rust", files{"Cargo.toml": "[package]\nname = \"api-server\"\nversion = \"0.1.0\"\n", "Cargo.lock": ""}, Rust, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "api-server")
			if !r.Hints.Lock {
				t.Fatal("lock")
			}
		}},
		{"rust workspace", files{"Cargo.toml": "[workspace]\nmembers = [\"a\", \"b\"]\n"}, Rust, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "")
		}},
		{"laravel", files{"composer.json": `{"require":{"laravel/framework":"^12.0"}}`, "artisan": "", "public/index.php": "", "bootstrap/app.php": "->withRouting(health: '/up')",
			"package.json": pkg(`"vite":"7.0.0","laravel-vite-plugin":"2.0.0"`, `"build":"vite build"`)}, Laravel, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.HealthPath, "/up")
			want(t, r.Hints.DocRoot, "public")
			if !r.Hints.Assets {
				t.Fatal("assets")
			}
		}},
		{"php plain", files{"index.php": "<?php echo 1;"}, PHP, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.DocRoot, "")
			want(t, r.Hints.BuildTool, "")
		}},
		{"php composer", files{"composer.json": `{"require":{"slim/slim":"4"}}`, "public/index.php": ""}, PHP, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.DocRoot, "public")
			want(t, r.Hints.BuildTool, "composer")
		}},
		{"rails", files{"Gemfile": "", "Gemfile.lock": "GEM\n  specs:\n    propshaft (1.1.0)\n    rails (8.0.2)\n", "bin/rails": "", "config/database.yml": "",
			"config/routes.rb": `get "up" => "rails/health#show"`}, Rails, 3000, "", func(t *testing.T, r *Result) {
			want(t, r.HealthPath, "/up")
			want(t, r.Hints.Entry, "assets")
			want(t, r.Hints.StartCmd, "./bin/rails db:prepare && exec ./bin/rails server -b 0.0.0.0 -p $PORT")
		}},
		{"sinatra", files{"Gemfile": "", "Gemfile.lock": "GEM\n  specs:\n    puma (6.0.0)\n    sinatra (4.0.0)\n", "config.ru": "run App"}, Ruby, 3000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "bundle exec puma -b tcp://0.0.0.0:$PORT")
		}},
		{"spring maven", files{"pom.xml": "<artifactId>spring-boot-starter-web</artifactId><artifactId>spring-boot-starter-actuator</artifactId>", "mvnw": ""}, Spring, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.BuildTool, "maven")
			want(t, r.HealthPath, "/actuator/health")
			if !r.Hints.Wrapper {
				t.Fatal("wrapper")
			}
		}},
		{"java gradle", files{"build.gradle.kts": "plugins { application }"}, Java, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.BuildTool, "gradle")
		}},
		{"dotnet", files{"src/Api/Api.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net8.0</TargetFramework><AssemblyName>Shop.Api</AssemblyName></PropertyGroup></Project>`,
			"src/Lib/Lib.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`, "tests/Api.Tests/Api.Tests.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"/>`}, DotNet, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "src/Api/Api.csproj")
			want(t, r.Hints.Runtime, "8.0")
			want(t, r.Hints.StartCmd, "dotnet Shop.Api.dll")
		}},
		{"dotnet old", files{"App.csproj": `<TargetFramework>net6.0</TargetFramework>`}, DotNet, 8080, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Runtime, "8.0")
		}},
		{"phoenix", files{"mix.exs": `def project, do: [app: :shop_web]
defp deps, do: [{:phoenix, "~> 1.8"}]
defp aliases, do: ["assets.deploy": ["esbuild default --minify"]]`}, Phoenix, 4000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.Entry, "shop_web")
			if !r.Hints.Assets {
				t.Fatal("assets.deploy alias")
			}
		}},
		{"elixir", files{"mix.exs": `[app: :worker, deps: []]`}, Elixir, 4000, "", func(t *testing.T, r *Result) {
			want(t, r.Hints.StartCmd, "/app/bin/worker start")
		}},
		{"static", files{"index.html": "<h1>hi</h1>"}, Static, StaticPort, "", nil},
		{"unknown", files{"README.md": "hi"}, Unknown, 3000, "", nil},
		// Markers decide the order: a Laravel app with Vite is still Laravel.
		{"rails with vite", files{"Gemfile": "", "bin/rails": "", "package.json": pkg(`"vite":"7"`, `"build":"vite build"`)}, Rails, 3000, "", func(t *testing.T, r *Result) {
			if !r.Hints.Assets {
				t.Fatal("assets")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := Detect(write(t, c.fs))
			if err != nil {
				t.Fatal(err)
			}
			if r.Framework != c.stack || r.Stack != c.stack || r.AppPort != c.port || r.PackageManager != c.pm {
				t.Fatalf("got framework=%s stack=%s port=%d pm=%q", r.Framework, r.Stack, r.AppPort, r.PackageManager)
			}
			if s, ok := Lookup(c.stack); ok && r.Language != s.Language {
				t.Fatalf("language %q", r.Language)
			}
			if c.check != nil {
				c.check(t, r)
			}
		})
	}
}

func want(t *testing.T, got, exp string) {
	t.Helper()
	if got != exp {
		t.Fatalf("got %q, want %q", got, exp)
	}
}

func TestDockerfileKeepsStack(t *testing.T) {
	r, err := Detect(write(t, files{"Dockerfile": "FROM x\nEXPOSE 9000\n", "go.mod": "module x\n", "main.go": "package main\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if r.Framework != Dockerfile || r.Stack != Go || r.AppPort != 9000 || !r.HasDockerfile {
		t.Fatalf("%+v", r)
	}
}

func TestDetectStaysInside(t *testing.T) {
	outside := write(t, files{"package.json": pkg(`"next":"16"`, ``), "big.txt": ""})
	dir := write(t, files{"index.html": ""})
	// A linked package.json that points outside the project is ignored.
	if err := os.Symlink(filepath.Join(outside, "package.json"), filepath.Join(dir, "package.json")); err != nil {
		t.Skip(err)
	}
	r, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Stack != Static {
		t.Fatalf("followed a link outside: %+v", r)
	}
	// Oversized files are not read.
	dir2 := write(t, files{"requirements.txt": "django\n" + strings.Repeat("#", maxRead+1)})
	r, _ = Detect(dir2)
	if r.Stack == Django {
		t.Fatal("read an oversized file")
	}
	// A link inside the project is fine.
	dir3 := write(t, files{"real/package.json": pkg(`"next":"16"`, ``)})
	if err := os.Symlink(filepath.Join(dir3, "real", "package.json"), filepath.Join(dir3, "package.json")); err != nil {
		t.Skip(err)
	}
	if r, _ = Detect(dir3); r.Stack != NextJS {
		t.Fatalf("inside link: %+v", r)
	}
}

func TestEveryStackHasATemplateKey(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Stacks {
		if seen[s.Key] || s.Template == "" || s.Port <= 0 || s.Language == "" {
			t.Fatalf("bad stack %+v", s)
		}
		seen[s.Key] = true
	}
	if slices.Contains(Keys(), Image) || slices.Contains(Keys(), Dockerfile) {
		t.Fatal("keys leak image or dockerfile")
	}
}

// The UI keeps its own copy of the stack list; it must match.
func TestFrontendStacksMatch(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "stacks.ts"))
	if err != nil {
		t.Skip(err)
	}
	re := regexp.MustCompile(`\{ key: '([a-z-]+)', group: '[a-z]+', pm: (true|false) \}`)
	var got []string
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		got = append(got, m[1])
		s, ok := Lookup(m[1])
		if !ok || s.UsesPM != (m[2] == "true") {
			t.Fatalf("stacks.ts %s: pm=%s, Go has %+v", m[1], m[2], s)
		}
	}
	keys := Keys()
	slices.Sort(keys)
	slices.Sort(got)
	if !slices.Equal(keys, got) {
		t.Fatalf("frontend %v\nbackend %v", got, keys)
	}
}
