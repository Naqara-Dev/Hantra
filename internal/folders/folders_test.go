package folders

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func touch(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(ds []Dir) []string {
	out := []string{}
	for _, d := range ds {
		out = append(out, d.Name+":"+d.Kind)
	}
	return out
}

func TestComplete(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "shop/.git", "Shopify", "site", ".config", "notes")
	touch(t, filepath.Join(root, "site", "package.json"))
	touch(t, filepath.Join(root, "shopping.txt"))

	sep := string(filepath.Separator)
	got := names(Complete(filepath.Join(root, "sh")))
	if len(got) != 2 || got[0] != "shop:git" || got[1] != "Shopify:" {
		t.Errorf("prefix: %v", got)
	}
	got = names(Complete(root + sep))
	if len(got) != 4 { // Shopify, notes, shop, site; no .config, no file
		t.Errorf("listing: %v", got)
	}
	got = names(Complete(filepath.Join(root, ".c")))
	if len(got) != 1 || got[0] != ".config:" {
		t.Errorf("hidden: %v", got)
	}
	if n := len(Complete(filepath.Join(root, "missing", "x"))); n != 0 {
		t.Errorf("missing dir gave %d", n)
	}
	if n := len(Complete("")); n != 0 {
		t.Errorf("empty gave %d", n)
	}
}

func TestCompleteHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	mkdirs(t, home, "projects/app/.git")
	for _, in := range []string{"~/proj", "proj"} {
		got := Complete(in)
		if len(got) != 1 || got[0].Path != filepath.Join(home, "projects") || got[0].Display != "~"+string(filepath.Separator)+"projects" {
			t.Errorf("%q: %+v", in, got)
		}
	}
	if got := Complete("~"); len(got) != 1 {
		t.Errorf("~: %+v", got)
	}
}

func TestSuggest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	mkdirs(t, home, "projects/old/.git", "projects/rust/hantra/.git", "projects/empty", "code/web", "Desktop/random", "elsewhere/x/.git")
	touch(t, filepath.Join(home, "code", "web", "package.json"))
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(home, "projects", "old"), old, old)

	got := Suggest(10)
	want := map[string]bool{"hantra:git": true, "web:project": true, "old:git": true}
	if len(got) != len(want) {
		t.Fatalf("got %v", names(got))
	}
	for _, n := range names(got) {
		if !want[n] {
			t.Errorf("unexpected %s", n)
		}
	}
	if got[len(got)-1].Name != "old" {
		t.Errorf("oldest should be last: %v", names(got))
	}
	if len(Suggest(1)) != 1 {
		t.Error("limit ignored")
	}
}
