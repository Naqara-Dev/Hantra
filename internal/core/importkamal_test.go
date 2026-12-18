package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hantra/internal/kamal"
)

func TestCreateProjectImportsKamal(t *testing.T) {
	c := newCore(t)
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "hi")
	write("config/deploy.yml", `service: legacy-shop
servers: [203.0.113.10]
proxy:
  host: shop.example.com
  ssl: false
env:
  clear:
    NODE_ENV: production
    "bad key": x
  secret:
    - API_TOKEN
    - FROM_OP
`)
	write(".kamal/secrets", "API_TOKEN=tok_123\nFROM_OP=$(op read x)\n")

	in, err := c.InspectFolder(context.Background(), dir)
	if err != nil || in.Existing == nil {
		t.Fatalf("inspect: %+v %v", in, err)
	}
	if !slices.Equal(in.Existing.Found, []string{"API_TOKEN"}) || !slices.Equal(in.Existing.Hosts, []string{"203.0.113.10"}) {
		t.Fatalf("existing: %+v", in.Existing)
	}

	pv, err := c.CreateProject(context.Background(), ProjectInput{Name: "Shop", SourceType: "local", LocalPath: dir, Framework: "static",
		AppPort: 80, Domain: "shop.example.com", ImportKamal: true})
	if err != nil {
		t.Fatal(err)
	}
	tg := pv.Target
	if tg.ServiceName != "legacy-shop" || tg.SSL {
		t.Errorf("service %q ssl %v", tg.ServiceName, tg.SSL)
	}
	if tg.EnvClear["NODE_ENV"] != "production" || len(tg.EnvClear) != 1 {
		t.Errorf("clear: %v", tg.EnvClear)
	}
	if !slices.Equal(tg.SecretKeys, []string{"API_TOKEN", "FROM_OP"}) {
		t.Errorf("secrets: %v", tg.SecretKeys)
	}
	if v, err := c.Vault.GetByName("target:"+tg.ID, "API_TOKEN"); err != nil || v != "tok_123" {
		t.Errorf("API_TOKEN: %q %v", v, err)
	}
	env, _ := c.Env(tg.ID)
	for _, s := range env.Secrets {
		if (s.Key == "FROM_OP") != (s.ID == "") {
			t.Errorf("secret %+v", s)
		}
	}

	r, err := c.Readiness(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, ch := range r.Checks {
		if ch.Key == "secrets" {
			found = true
			if ch.State != CheckFail || ch.Params["names"] != "FROM_OP" {
				t.Errorf("secrets check: %+v", ch)
			}
		}
	}
	if !found {
		t.Error("no secrets check")
	}

	// Without the option nothing is copied.
	dir2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir2, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(dir2, "index.html"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(dir2, kamal.PathDeploy), []byte("service: other\nenv:\n  clear:\n    A: b\n"), 0o600)
	pv2, err := c.CreateProject(context.Background(), ProjectInput{Name: "Second", SourceType: "local", LocalPath: dir2, Framework: "static", AppPort: 80})
	if err != nil {
		t.Fatal(err)
	}
	if len(pv2.Target.EnvClear) != 0 || pv2.Target.ServiceName == "other" {
		t.Errorf("imported without asking: %+v", pv2.Target)
	}
}
