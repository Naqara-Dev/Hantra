package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestEnvFiles(t *testing.T) {
	c := newCore(t)
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<h1>hi</h1>")
	write(".env", "A=1\nB=2\n")
	write(".env.example", "A=\nB=\nC=\n")
	write(".env.production", "DATABASE_URL=postgres://x\n")
	write(".env.empty", "# nothing\n")
	write(".envrc", "export X=1\n")
	write("app.env", "X=1\n")
	pv, err := c.CreateProject(context.Background(), ProjectInput{Name: "Site", SourceType: "local", LocalPath: dir, Framework: "static", AppPort: 8080})
	if err != nil {
		t.Fatal(err)
	}
	files, err := c.EnvFiles(pv.Target.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, f := range files {
		got = append(got, f.Name)
	}
	want := []string{".env.production", ".env", ".env.example"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if files[2].Keys != 3 {
		t.Errorf("keys: %+v", files[2])
	}
}
