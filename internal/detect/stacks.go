package detect

const (
	Dockerfile = "dockerfile"
	Image      = "image"
	Unknown    = "unknown"

	// Node servers
	NextJS     = "nextjs"
	Nuxt       = "nuxt"
	SvelteKit  = "sveltekit"
	AstroSSR   = "astro-ssr"
	Remix      = "remix"
	SolidStart = "solidstart"
	NestJS     = "nestjs"
	AngularSSR = "angular-ssr"
	Node       = "node"
	Bun        = "bun"
	Deno       = "deno"

	// Static builds
	Vite            = "vite"
	Angular         = "angular"
	CRA             = "cra"
	Gatsby          = "gatsby"
	Docusaurus      = "docusaurus"
	Astro           = "astro"
	SvelteKitStatic = "sveltekit-static"
	Static          = "static"

	// Other languages
	Django  = "django"
	FastAPI = "fastapi"
	Flask   = "flask"
	Python  = "python"
	Go      = "go"
	Rust    = "rust"
	Laravel = "laravel"
	PHP     = "php"
	Rails   = "rails"
	Ruby    = "ruby"
	Spring  = "spring"
	Java    = "java"
	DotNet  = "dotnet"
	Phoenix = "phoenix"
	Elixir  = "elixir"
)

// Stack describes a template Hantra can generate.
type Stack struct {
	Key      string `json:"key"`
	Language string `json:"language"`
	Template string `json:"template"` // Dockerfile.<template>.tmpl
	Port     int    `json:"port"`
	UsesPM   bool   `json:"usesPm"` // the Node package manager matters
}

// Stacks lists every stack in the order the UI shows them.
var Stacks = []Stack{
	{NextJS, "node", "nextjs", 3000, true},
	{Nuxt, "node", "node", 3000, true},
	{SvelteKit, "node", "node", 3000, true},
	{AstroSSR, "node", "node", 4321, true},
	{Remix, "node", "node", 3000, true},
	{SolidStart, "node", "node", 3000, true},
	{AngularSSR, "node", "node", 4000, true},
	{NestJS, "node", "node", 3000, true},
	{Node, "node", "node", 3000, true},
	{Bun, "bun", "bun", 3000, false},
	{Deno, "deno", "deno", 8000, false},
	{Vite, "static", "vite", StaticPort, true},
	{Angular, "static", "vite", StaticPort, true},
	{CRA, "static", "vite", StaticPort, true},
	{Gatsby, "static", "vite", StaticPort, true},
	{Docusaurus, "static", "vite", StaticPort, true},
	{Astro, "static", "vite", StaticPort, true},
	{SvelteKitStatic, "static", "vite", StaticPort, true},
	{Static, "static", "static", StaticPort, false},
	{Django, "python", "python", 8000, false},
	{FastAPI, "python", "python", 8000, false},
	{Flask, "python", "python", 8000, false},
	{Python, "python", "python", 8000, false},
	{Go, "go", "go", 8080, false},
	{Rust, "rust", "rust", 8080, false},
	{Laravel, "php", "php", 8080, false},
	{PHP, "php", "php", 8080, false},
	{Rails, "ruby", "ruby", 3000, false},
	{Ruby, "ruby", "ruby", 3000, false},
	{Spring, "java", "java", 8080, false},
	{Java, "java", "java", 8080, false},
	{DotNet, "dotnet", "dotnet", 8080, false},
	{Phoenix, "elixir", "elixir", 4000, false},
	{Elixir, "elixir", "elixir", 4000, false},
	{Image, "image", "image", 80, false},
}

// Lookup finds a stack by key.
func Lookup(key string) (Stack, bool) {
	for _, s := range Stacks {
		if s.Key == key {
			return s, true
		}
	}
	return Stack{}, false
}

// Keys lists the stacks a source folder can use (everything but image).
func Keys() []string {
	out := make([]string, 0, len(Stacks))
	for _, s := range Stacks {
		if s.Key != Image {
			out = append(out, s.Key)
		}
	}
	return out
}
