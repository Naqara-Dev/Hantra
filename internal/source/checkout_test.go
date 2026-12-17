package source

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func commitFile(t *testing.T, repo *git.Repository, dir, name, body string) plumbing.Hash {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	wt, _ := repo.Worktree()
	if _, err := wt.Add(name); err != nil {
		t.Fatal(err)
	}
	h, err := wt.Commit(body, &git.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@example.com", When: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// Cloning, then syncing a new commit, then a branch that only exists on
// the remote: the paths a git project goes through on every deploy.
func TestCheckoutRemote(t *testing.T) {
	up := t.TempDir()
	src, err := git.PlainInitWithOptions(up, &git.PlainInitOptions{InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")}})
	if err != nil {
		t.Fatal(err)
	}
	first := commitFile(t, src, up, "index.html", "one")

	dir := t.TempDir()
	repo, err := git.PlainClone(dir, false, &git.CloneOptions{URL: up, ReferenceName: plumbing.NewBranchReferenceName("main"), SingleBranch: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkoutRemote(repo, "main")
	if err != nil || got != first.String() {
		t.Fatalf("after clone: %s %v", got, err)
	}

	second := commitFile(t, src, up, "index.html", "two")
	// a stray local edit must not survive a deploy
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("local edit"), 0o644)
	fetch := func() {
		err := repo.Fetch(&git.FetchOptions{RemoteName: "origin", Force: true, RefSpecs: []config.RefSpec{"+refs/heads/*:refs/remotes/origin/*"}})
		if err != nil && err != git.NoErrAlreadyUpToDate {
			t.Fatal(err)
		}
	}
	fetch()
	got, err = checkoutRemote(repo, "main")
	if err != nil || got != second.String() {
		t.Fatalf("after a new commit: %s %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.html")); string(b) != "two" {
		t.Fatalf("worktree has %q", b)
	}

	// A branch that was never checked out locally.
	wt, _ := src.Worktree()
	if err := wt.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName("dev"), Create: true}); err != nil {
		t.Fatal(err)
	}
	dev := commitFile(t, src, up, "index.html", "dev")
	fetch()
	got, err = checkoutRemote(repo, "dev")
	if err != nil || got != dev.String() {
		t.Fatalf("new branch: %s %v", got, err)
	}
	if _, err := checkoutRemote(repo, "missing"); err == nil {
		t.Fatal("missing branch accepted")
	}
}
