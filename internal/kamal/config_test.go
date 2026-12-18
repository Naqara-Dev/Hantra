package kamal

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"hantra/internal/apperr"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("missing golden %s (run go test -update): %v", p, err)
	}
	if string(want) != string(got) {
		t.Fatalf("%s differs.\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func fileByPath(files []File, p string) []byte {
	for _, f := range files {
		if f.Path == p {
			return f.Content
		}
	}
	return nil
}

func TestRenderWithDomain(t *testing.T) {
	files, err := Render(Input{
		Service: "shop", Host: "203.0.113.10", Domain: "shop.example.com", SSL: true, AppPort: 3000,
		HealthPath: "/", Arch: "amd64", SSHUser: "root", SSHPort: 22,
		EnvClear:   map[string]string{"NODE_ENV": "production", "NEXT_PUBLIC_API_URL": "https://api.example.com"},
		SecretKeys: []string{"DATABASE_URL", "AUTH_SECRET"},
		Framework:  "nextjs", PackageManager: "pnpm", HasBuild: true, NextStandalone: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "deploy_domain.yml", fileByPath(files, PathDeploy))
	golden(t, "secrets_domain", fileByPath(files, PathSecrets))
	golden(t, "dockerfile_nextjs", fileByPath(files, PathDockerfile))
}

func TestRenderNoDomainExistingDockerfile(t *testing.T) {
	files, err := Render(Input{
		Service: "api", Host: "198.51.100.7", AppPort: 8080, Arch: "arm64", SSHUser: "deploy", SSHPort: 2222,
		DockerfileMode: "existing", SSL: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("existing Dockerfile must not generate Dockerfile.hantra, got %d files", len(files))
	}
	golden(t, "deploy_nodomain.yml", fileByPath(files, PathDeploy))
}

func TestServiceName(t *testing.T) {
	for in, want := range map[string]string{"My Shop!": "my-shop", "123app": "app-123app", "  ": "app", "next_app.v2": "next-app-v2"} {
		if got := ServiceName(in); got != want {
			t.Errorf("ServiceName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOwnershipChecks(t *testing.T) {
	dir := t.TempDir()
	files, _ := Render(Input{Service: "a", Host: "1.2.3.4", AppPort: 3000, Framework: "static"})
	if err := Check(dir, files, nil); err != nil {
		t.Fatal(err)
	}
	managed, err := Write(dir, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Rewriting the same content is fine.
	if err := Check(dir, files, managed); err != nil {
		t.Fatal(err)
	}
	// The user edits deploy.yml by hand.
	p := filepath.Join(dir, "config", "deploy.yml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, append(b, []byte("# my tweak\n")...), 0o644)
	files2, _ := Render(Input{Service: "a", Host: "1.2.3.5", AppPort: 3000, Framework: "static"})
	if err := Check(dir, files2, managed); !apperr.Is(err, apperr.ConfigEdited) {
		t.Fatalf("expected CONFIG_EDITED, got %v", err)
	}
	// A deploy.yml written by someone else.
	_ = os.WriteFile(p, []byte("service: mine\n"), 0o644)
	if err := Check(dir, files2, managed); !apperr.Is(err, apperr.ConfigForeign) {
		t.Fatalf("expected CONFIG_FOREIGN, got %v", err)
	}
	im, err := Import(dir)
	if err != nil || im.Service != "mine" {
		t.Fatalf("import: %+v %v", im, err)
	}
}

func TestDockerignoreNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".dockerignore"), []byte("mine\n"), 0o644)
	files, _ := Render(Input{Service: "a", Host: "h", AppPort: 1, Framework: "static"})
	if _, err := Write(dir, files, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".dockerignore"))
	if string(b) != "mine\n" {
		t.Fatal(".dockerignore was overwritten")
	}
}

func TestWriteRefusesLinks(t *testing.T) {
	outside := t.TempDir()
	files := []File{{Path: PathSecrets, Content: []byte("A=$A\n"), Owned: true}}

	// .kamal is a link to a folder outside the project
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, ".kamal")); err != nil {
		t.Skip("symlinks not available:", err)
	}
	if _, err := Write(dir, files, nil); !apperr.Is(err, apperr.ConfigLink) {
		t.Fatalf("linked folder: got %v", err)
	}
	if err := Check(dir, files, nil); !apperr.Is(err, apperr.ConfigLink) {
		t.Fatalf("check through linked folder: got %v", err)
	}

	// the file itself is a link
	dir = t.TempDir()
	os.Mkdir(filepath.Join(dir, ".kamal"), 0o755)
	target := filepath.Join(outside, "victim")
	os.WriteFile(target, []byte("keep"), 0o644)
	os.Symlink(target, filepath.Join(dir, ".kamal", "secrets"))
	if _, err := Write(dir, files, nil); !apperr.Is(err, apperr.ConfigLink) {
		t.Fatalf("linked file: got %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatal("wrote through a link")
	}

	// a non owned file that is a dangling link is not followed either
	dir = t.TempDir()
	os.Symlink(filepath.Join(outside, "new"), filepath.Join(dir, PathIgnore))
	if _, err := Write(dir, []File{{Path: PathIgnore, Content: []byte("x")}}, nil); !apperr.Is(err, apperr.ConfigLink) {
		t.Fatalf("dangling link: got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); err == nil {
		t.Fatal("created a file through a dangling link")
	}

	// escaping paths
	for _, p := range []string{"../x", "/etc/x", "", "a/../../x"} {
		if _, err := safePath(dir, p); !apperr.Is(err, apperr.ConfigLink) {
			t.Fatalf("%q: got %v", p, err)
		}
	}
}

func TestWriteReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	files := []File{{Path: PathDeploy, Content: []byte(Marker + "\nservice: a\n"), Owned: true}}
	if _, err := Write(dir, files, nil); err != nil {
		t.Fatal(err)
	}
	files[0].Content = []byte(Marker + "\nservice: b\n")
	if _, err := Write(dir, files, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config", "deploy.yml"))
	if string(b) != string(files[0].Content) {
		t.Fatalf("got %q", b)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "config", ".hantra-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestIsolated(t *testing.T) {
	in := []byte("service: a\nhooks_path: .kamal/evil\nsecrets_path: .kamal/x\nenv:\n  clear:\n    secrets_path: kept\n")
	got := string(Isolated(in, "/hantra"))
	want := "service: a\nenv:\n  clear:\n    secrets_path: kept\n\nhooks_path: /hantra/hooks\nsecrets_path: /hantra/secrets\n"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	if got := string(Isolated([]byte("service: a"), "/h")); got != "service: a\n\nhooks_path: /h/hooks\nsecrets_path: /h/secrets\n" {
		t.Fatalf("no trailing newline: %q", got)
	}
}

func TestSharedProxyConfig(t *testing.T) {
	files, err := Render(Input{Service: "shop", Host: "203.0.113.10", Domain: "shop.example.com", SSL: true, AppPort: 3000,
		HealthPath: "/up", Arch: "amd64", SSHUser: "root", SSHPort: 22, Framework: "static", ProxyPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	var deploy string
	for _, f := range files {
		if f.Path == PathDeploy {
			deploy = string(f.Content)
		}
	}
	for _, want := range []string{"ssl: false", "run:\n    http_port: 8080\n    https_port: 8081\n    bind_ips:\n      - 127.0.0.1"} {
		if !strings.Contains(deploy, want) {
			t.Errorf("missing %q in:\n%s", want, deploy)
		}
	}
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(deploy), &raw); err != nil {
		t.Fatalf("invalid yaml: %v", err)
	}
}
