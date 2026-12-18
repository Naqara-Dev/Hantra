package kamal

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestImportExistingSetup(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "id_rsa")
	_ = os.WriteFile(outside, []byte("PRIVATE"), 0o600)
	t.Setenv("FROM_SHELL", "shell-value")
	writeFiles(t, dir, map[string]string{
		"config/deploy.yml": `service: shop
image: team/shop
servers:
  web:
    hosts:
      - 203.0.113.10
      - 203.0.113.11
  job:
    hosts:
      - 203.0.113.12: [jobs]
    cmd: bin/jobs
proxy:
  ssl: true
  host: shop.example.com
  app_port: 3000
env:
  clear:
    RAILS_ENV: production
    WEB_CONCURRENCY: 2
  secret:
    - RAILS_MASTER_KEY
    - DATABASE_URL
    - STRIPE_KEY
    - DB_PASSWORD:MAIN_DB_PASSWORD
    - SHELL_ONLY
    - LEAK
    - FROM_OP
`,
		".kamal/secrets": `# Secrets
KAMAL_REGISTRY_PASSWORD=$KAMAL_REGISTRY_PASSWORD
RAILS_MASTER_KEY=$(cat config/master.key)
DATABASE_URL=$DATABASE_URL
STRIPE_KEY="sk_live_literal"
MAIN_DB_PASSWORD='pa$$word'
SHELL_ONLY=$FROM_SHELL
LEAK=$(cat ` + outside + `)
FROM_OP=$(op read op://vault/item/field)
`,
		"config/master.key": "abc123\n",
		".env":              "DATABASE_URL=postgres://local\n",
		".env.production":   "DATABASE_URL=\"postgres://prod\"\n",
	})
	im, err := Import(dir)
	if err != nil {
		t.Fatal(err)
	}
	if im.Service != "shop" || im.Domain != "shop.example.com" || im.AppPort != 3000 || !im.SSL {
		t.Errorf("proxy: %+v", im)
	}
	if !slices.Equal(im.Hosts, []string{"203.0.113.10", "203.0.113.11", "203.0.113.12"}) {
		t.Errorf("hosts: %v", im.Hosts)
	}
	if im.EnvClear["WEB_CONCURRENCY"] != "2" || im.EnvClear["RAILS_ENV"] != "production" {
		t.Errorf("clear: %v", im.EnvClear)
	}
	want := map[string]string{
		"RAILS_MASTER_KEY": "abc123",
		"DATABASE_URL":     "postgres://prod",
		"STRIPE_KEY":       "sk_live_literal",
		"DB_PASSWORD":      "pa$$word",
	}
	for k, v := range want {
		if got, ok := im.SecretValue(k); !ok || got != v {
			t.Errorf("%s = %q, %v", k, got, ok)
		}
	}
	for _, k := range []string{"SHELL_ONLY", "LEAK", "FROM_OP"} {
		if v, ok := im.SecretValue(k); ok {
			t.Errorf("%s should not resolve, got %q", k, v)
		}
	}
	if len(im.SecretKeys) != 7 || len(im.Found) != 4 {
		t.Errorf("keys %v found %v", im.SecretKeys, im.Found)
	}
}

func TestReadSecretsStaysInside(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "key")
	_ = os.WriteFile(secret, []byte("x"), 0o600)
	_ = os.Symlink(secret, filepath.Join(dir, "link"))
	writeFiles(t, dir, map[string]string{".kamal/secrets": "A=$(cat link)\nB=$(cat ../key)\n"})
	if got := ReadSecrets(dir); len(got) != 0 {
		t.Errorf("read outside the project: %v", got)
	}
}
