package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hantra/internal/apperr"
	"hantra/internal/events"
	"hantra/internal/store"
	"hantra/internal/vault"
)

func newCore(t *testing.T) *Core {
	t.Helper()
	c, err := New(t.TempDir(), vault.NewMemKeyring(), events.Nop{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.DB.Close() })
	if err := c.Vault.Init(vault.ModeKeychain, ""); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestParseDotenv(t *testing.T) {
	in := "# c\nexport PORT=4000\nDATABASE_URL=\"postgres://u:p@h/db\"\nNEXT_PUBLIC_URL=https://x.y # note\nMULTI=\"a\nb\"\nPORT=5000\nbad line\n"
	got := ParseDotenv(in)
	want := map[string]DotenvEntry{
		"PORT":            {Key: "PORT", Value: "5000"},
		"DATABASE_URL":    {Key: "DATABASE_URL", Value: "postgres://u:p@h/db", IsSecret: true},
		"NEXT_PUBLIC_URL": {Key: "NEXT_PUBLIC_URL", Value: "https://x.y"},
		"MULTI":           {Key: "MULTI", Value: "a\nb"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, e := range got {
		if want[e.Key] != e {
			t.Errorf("%s: got %+v want %+v", e.Key, e, want[e.Key])
		}
	}
}

func TestSaveEnvKeepsSecretsInVault(t *testing.T) {
	c := newCore(t)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("hi"), 0o644)
	pv, err := c.CreateProject(context.Background(), ProjectInput{Name: "Site", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	tid := pv.Target.ID
	if pv.Target.ServiceName != "site" {
		t.Fatalf("service %q", pv.Target.ServiceName)
	}
	_, err = c.SaveEnv(tid, EnvInput{
		Clear:   []EnvVar{{Key: "NODE_ENV", Value: "production"}},
		Secrets: []SecretInput{{Key: "API_TOKEN", Value: "tok_live_123456789"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The value is not in the targets table.
	var raw string
	_ = c.DB.DB.QueryRow(`SELECT env_clear || secret_keys FROM targets WHERE id = ?`, tid).Scan(&raw)
	if strings.Contains(raw, "tok_live") {
		t.Fatal("secret leaked into targets table")
	}
	env, _ := c.Env(tid)
	if len(env.Secrets) != 1 || env.Secrets[0].Hint != "••••6789" {
		t.Fatalf("env %+v", env)
	}
	// Keep without value keeps the stored secret.
	if _, err := c.SaveEnv(tid, EnvInput{Secrets: []SecretInput{{Key: "API_TOKEN", Keep: true}}}); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.RevealSecret(tid, "API_TOKEN"); v != "tok_live_123456789" {
		t.Fatalf("got %q", v)
	}
	// Removing the key deletes it from the vault.
	if _, err := c.SaveEnv(tid, EnvInput{}); err != nil {
		t.Fatal(err)
	}
	if items, _ := c.Vault.List("target:" + tid); len(items) != 0 {
		t.Fatal("secret should be deleted")
	}
	// Duplicate or reserved names are rejected.
	_, err = c.SaveEnv(tid, EnvInput{Clear: []EnvVar{{Key: "A", Value: "1"}}, Secrets: []SecretInput{{Key: "A", Value: "x"}}})
	if !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	_, err = c.SaveEnv(tid, EnvInput{Secrets: []SecretInput{{Key: "HANTRA_SSH_KEY", Value: "x"}}})
	if !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("expected invalid for reserved name, got %v", err)
	}
}

func TestDeployNeedsServer(t *testing.T) {
	c := newCore(t)
	dir := t.TempDir()
	pv, _ := c.CreateProject(context.Background(), ProjectInput{Name: "x", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080})
	if _, err := c.Deploy(context.Background(), pv.Target.ID, DeployOptions{}); !apperr.Is(err, apperr.ServerNotReady) {
		t.Fatalf("expected SERVER_NOT_READY, got %v", err)
	}
	c.Vault.Lock()
	if _, err := c.Deploy(context.Background(), pv.Target.ID, DeployOptions{}); !apperr.Is(err, apperr.VaultLocked) {
		t.Fatalf("expected VAULT_LOCKED, got %v", err)
	}
}

func TestKamalArgs(t *testing.T) {
	cases := map[string]string{
		KindSetup:    "setup --version=v2",
		KindDeploy:   "deploy --version=v2",
		KindRollback: "rollback v2 --version=v2",
		KindRestart:  "app boot --version=v1",
		KindPrune:    "prune all --version=v1",
		KindRemove:   "app remove --version=v1",
	}
	for kind, want := range cases {
		if got := strings.Join(kamalArgs(kind, "v2", "v1"), " "); got != want {
			t.Errorf("%s: %q", kind, got)
		}
	}
	// Never the whole-server "kamal remove", and never a git lookup.
	for _, kind := range []string{KindRemove, KindLockRelease, KindPrune} {
		args := kamalArgs(kind, "", "")
		if args[0] == "remove" {
			t.Errorf("%s removes the shared proxy: %v", kind, args)
		}
		if !strings.Contains(strings.Join(args, " "), "--version=") {
			t.Errorf("%s without a version: %v", kind, args)
		}
	}
}

func TestStageAdvanceIsMonotonic(t *testing.T) {
	c := newCore(t)
	run := &store.Run{ID: "r", Stages: newStages(KindDeploy), Stage: "prepare"}
	rc := &runCtx{c: c, ar: &activeRun{run: run}}
	rc.mu.Lock()
	rc.advance("push")
	rc.advance("build")
	rc.mu.Unlock()
	if run.Stage != "push" || run.Stages[1].Status != "done" || run.Stages[2].Status != "running" {
		t.Fatalf("got %+v", run.Stages)
	}
}
