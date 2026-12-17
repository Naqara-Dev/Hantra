// Package source prepares the folder Kamal builds from and decides the
// version label of each deploy.
package source

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
)

type VersionInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	Dirty   bool   `json:"dirty"`
	IsGit   bool   `json:"isGit"`
}

// Version returns the label for a deploy:
//   - git repo, clean:      short SHA            a1b2c3d
//   - git repo, dirty:      short SHA + time     a1b2c3d-20261217093000
//   - not a git repo:       time                 20261217093000
func Version(ctx context.Context, dir string, now time.Time) VersionInfo {
	stamp := now.UTC().Format("20060102150405")
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return VersionInfo{Version: stamp}
	}
	info, ok := gitCLI(ctx, dir)
	if !ok {
		info, ok = goGit(dir)
	}
	if !ok || info.Commit == "" {
		return VersionInfo{Version: stamp}
	}
	info.IsGit = true
	info.Version = info.Commit
	if info.Dirty {
		info.Version += "-" + stamp
	}
	return info
}

// Hantra's own generated files should not make a tree count as dirty.
var ignoredDirty = map[string]bool{
	"config/deploy.yml": true, ".kamal/secrets": true, "Dockerfile.hantra": true, ".dockerignore": true,
	"config/": true, ".kamal/": true,
}

func gitCLI(ctx context.Context, dir string) (VersionInfo, bool) {
	if _, err := exec.LookPath("git"); err != nil {
		return VersionInfo{}, false
	}
	run := func(args ...string) (string, bool) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		hideWindow(cmd)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err == nil
	}
	sha, ok := run("rev-parse", "--short=7", "HEAD")
	if !ok {
		return VersionInfo{}, false
	}
	subject, _ := run("log", "-1", "--format=%s")
	status, _ := run("status", "--porcelain", "--untracked-files=normal")
	dirty := false
	for _, line := range strings.Split(status, "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.Trim(strings.TrimSpace(line[3:]), `"`)
		if !ignoredDirty[p] {
			dirty = true
		}
	}
	return VersionInfo{Commit: sha, Subject: subject, Dirty: dirty}, true
}

func goGit(dir string) (VersionInfo, bool) {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return VersionInfo{}, false
	}
	head, err := repo.Head()
	if err != nil {
		return VersionInfo{}, false
	}
	info := VersionInfo{Commit: head.Hash().String()[:7]}
	if c, err := repo.CommitObject(head.Hash()); err == nil {
		info.Subject = strings.SplitN(c.Message, "\n", 2)[0]
	}
	if wt, err := repo.Worktree(); err == nil {
		if st, err := wt.Status(); err == nil {
			for p, s := range st {
				if ignoredDirty[p] {
					continue
				}
				if s.Worktree != git.Unmodified || s.Staging != git.Unmodified {
					info.Dirty = true
					break
				}
			}
		}
	}
	return info, true
}
