// Package folders suggests and completes local project folders as the user
// types a path, so nobody has to dig through a file dialog.
package folders

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"hantra/internal/validate"
)

// Dir is one folder in a suggestion list.
type Dir struct {
	Path    string `json:"path"`    // absolute
	Display string `json:"display"` // with ~ for the home folder
	Name    string `json:"name"`
	Kind    string `json:"kind"` // "git", "project" or ""
}

const maxItems = 60

// projectFiles mark a folder as a project even without git.
var projectFiles = []string{
	"package.json", "go.mod", "Cargo.toml", "composer.json", "Gemfile", "pyproject.toml",
	"requirements.txt", "mix.exs", "Dockerfile", "pom.xml", "build.gradle", "build.gradle.kts",
	"deno.json", "manage.py", "index.html", "pubspec.yaml", "Package.swift",
}

// Kind tells whether dir looks like a git repository or a project.
func Kind(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return "git"
	}
	for _, f := range projectFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return "project"
		}
	}
	return ""
}

// Complete lists the folders that match what the user has typed so far:
// "~/proj" lists folders in the home folder starting with "proj", and
// "~/projects/" lists everything in ~/projects. A relative path counts
// from the home folder. Hidden folders show up only when the typed name
// starts with a dot.
func Complete(input string) []Dir {
	home, _ := os.UserHomeDir()
	in := validate.ExpandHome(input)
	if in == "" {
		return []Dir{}
	}
	if !filepath.IsAbs(in) && home != "" {
		in = filepath.Join(home, in)
	}
	dir, prefix := in, ""
	if !endsWithSep(input) {
		dir, prefix = filepath.Dir(in), filepath.Base(in)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []Dir{}
	}
	lp := strings.ToLower(prefix)
	out := []Dir{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(name), lp) {
			continue
		}
		p := filepath.Join(dir, name)
		if !isDir(e, p) {
			continue
		}
		out = append(out, Dir{Path: p, Display: display(p, home), Name: name})
		if len(out) >= maxItems*4 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		// Exact-case matches first, then alphabetical without case.
		ei, ej := strings.HasPrefix(out[i].Name, prefix), strings.HasPrefix(out[j].Name, prefix)
		if ei != ej {
			return ei
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	if len(out) > maxItems {
		out = out[:maxItems]
	}
	for i := range out {
		out[i].Kind = Kind(out[i].Path)
	}
	return out
}

// roots are the usual places people keep code, relative to home.
var roots = []string{
	"projects", "Projects", "code", "Code", "dev", "Dev", "Developer", "src", "source", "repos", "Repos",
	"workspace", "Workspace", "work", "Work", "git", "GitHub", "Sites", "go/src",
	"Documents/GitHub", "Documents/Projects", "Documents/code", "Desktop",
}

// Suggest finds project folders in the usual places, newest first, up to
// limit. It looks two levels deep, so ~/projects/rust/app is found too.
func Suggest(limit int) []Dir {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return []Dir{}
	}
	type found struct {
		d   Dir
		mod time.Time
	}
	seen := map[string]bool{}
	var all []found
	add := func(p string) bool {
		k := Kind(p)
		if k == "" {
			return false
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil || seen[real] {
			return true
		}
		seen[real] = true
		st, err := os.Stat(p)
		if err != nil {
			return true
		}
		mod := st.ModTime()
		// Git touches its index on every commit and checkout, which says
		// more about recent work than the folder's own time.
		if gi, err := os.Stat(filepath.Join(p, ".git", "index")); err == nil && gi.ModTime().After(mod) {
			mod = gi.ModTime()
		}
		all = append(all, found{Dir{Path: p, Display: display(p, home), Name: filepath.Base(p), Kind: k}, mod})
		return true
	}
	scanned := 0
	var visited []os.FileInfo
	for _, r := range roots {
		base := filepath.Join(home, filepath.FromSlash(r))
		// "projects" and "Projects" are one folder on macOS and Windows.
		bi, err := os.Stat(base)
		if err != nil || !bi.IsDir() || sameAsAny(bi, visited) {
			continue
		}
		visited = append(visited, bi)
		level1, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range level1 {
			if scanned > 2000 {
				break
			}
			scanned++
			p := filepath.Join(base, e.Name())
			if strings.HasPrefix(e.Name(), ".") || !isDir(e, p) {
				continue
			}
			if add(p) {
				continue
			}
			// A grouping folder such as ~/projects/rust: look one level in.
			level2, err := os.ReadDir(p)
			if err != nil {
				continue
			}
			for _, e2 := range level2 {
				scanned++
				q := filepath.Join(p, e2.Name())
				if !strings.HasPrefix(e2.Name(), ".") && isDir(e2, q) {
					add(q)
				}
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].mod.After(all[j].mod) })
	out := []Dir{}
	for i := 0; i < len(all) && i < limit; i++ {
		out = append(out, all[i].d)
	}
	return out
}

func sameAsAny(fi os.FileInfo, list []os.FileInfo) bool {
	for _, o := range list {
		if os.SameFile(fi, o) {
			return true
		}
	}
	return false
}

func isDir(e os.DirEntry, p string) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&os.ModeSymlink != 0 {
		st, err := os.Stat(p)
		return err == nil && st.IsDir()
	}
	return false
}

func endsWithSep(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasSuffix(s, "/") || strings.HasSuffix(s, `\`) || s == "~"
}

func display(p, home string) string {
	if home != "" {
		if p == home {
			return "~"
		}
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return "~" + string(filepath.Separator) + rel
		}
	}
	return p
}
