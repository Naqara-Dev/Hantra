package source

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	xssh "golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/validate"
)

var now = time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)

func TestVersionNonGit(t *testing.T) {
	v := Version(context.Background(), t.TempDir(), now)
	if v.Version != "20261217093000" || v.IsGit {
		t.Fatalf("got %+v", v)
	}
}

func gitInit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init", "-q")
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	run("add", ".")
	run("commit", "-q", "-m", "first commit")
	return dir
}

func TestVersionGitClean(t *testing.T) {
	dir := gitInit(t)
	v := Version(context.Background(), dir, now)
	if !regexp.MustCompile(`^[0-9a-f]{7}$`).MatchString(v.Version) || v.Dirty || v.Subject != "first commit" {
		t.Fatalf("got %+v", v)
	}
	// Hantra's own files do not make the tree dirty.
	_ = os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "config", "deploy.yml"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile.hantra"), []byte("x"), 0o644)
	if v2 := Version(context.Background(), dir, now); v2.Dirty {
		t.Fatalf("generated files made tree dirty: %+v", v2)
	}
}

func TestVersionGitDirty(t *testing.T) {
	dir := gitInit(t)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed"), 0o644)
	v := Version(context.Background(), dir, now)
	if !regexp.MustCompile(`^[0-9a-f]{7}-20261217093000$`).MatchString(v.Version) || !v.Dirty {
		t.Fatalf("got %+v", v)
	}
	// go-git fallback agrees.
	g, ok := goGit(dir)
	if !ok || !g.Dirty {
		t.Fatalf("go-git fallback: %+v", g)
	}
}

func TestCleanURL(t *testing.T) {
	// A token in the URL is refused, never silently stripped.
	if _, err := CleanURL("https://user:ghp_secret@github.com/acme/app.git"); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("credentials accepted: %v", err)
	}
	if _, err := CleanURL("not a url"); err == nil {
		t.Fatal("expected error")
	}
	if u, _ := CleanURL("git@github.com:acme/app.git"); u != "git@github.com:acme/app.git" {
		t.Fatal("scp url changed")
	}
	if HostOf("ssh://git@git.kantor.co.id:2222/a/b") != "git.kantor.co.id:2222" || HostOf("https://GitHub.com/a/b") != "github.com" || HostOf("nope") != "" {
		t.Fatal("HostOf")
	}
}

func TestMethodFor(t *testing.T) {
	https, _ := ParseURL("https://github.com/a/b")
	http, _ := ParseURL("http://10.0.0.5/a/b")
	ssh, _ := ParseURL("git@github.com:a/b")
	tok := Auth{Kind: "token", Token: "abcdefgh12"}
	key := Auth{Kind: "ssh_key", PrivateKey: "junk"}
	for _, c := range []struct {
		a    Auth
		r    validate.Repo
		code apperr.Code
	}{
		{tok, ssh, apperr.Invalid},
		{tok, http, apperr.Invalid},
		{key, https, apperr.Invalid},
		{Auth{}, ssh, apperr.GitAuthFailed},
		{key, ssh, apperr.KeyInvalid},
	} {
		_, err := c.a.methodFor(c.r, "")
		if !apperr.Is(err, c.code) {
			t.Errorf("%s over %s: %v, want %s", c.a.Kind, c.r.Scheme, err, c.code)
		}
	}
	if m, err := tok.methodFor(https, ""); err != nil || m == nil {
		t.Fatalf("token over https: %v", err)
	}
	if m, err := (Auth{}).methodFor(https, ""); err != nil || m != nil {
		t.Fatalf("public https: %v", err)
	}
}

func TestHostKeyID(t *testing.T) {
	for in, want := range map[string]string{"github.com:22": "github.com", "Git.Kantor.co.id:2222": "git.kantor.co.id:2222", "github.com": "github.com", "[2001:db8::1]:22": "2001:db8::1", "[2001:db8::1]:2222": "[2001:db8::1]:2222"} {
		if got := HostKeyID(in); got != want {
			t.Errorf("HostKeyID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHostKeyCallback(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := xssh.NewSignerFromKey(priv)
	key := signer.PublicKey()
	line := strings.TrimSpace(string(xssh.MarshalAuthorizedKey(key)))
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	otherSigner, _ := xssh.NewSignerFromKey(other)
	otherLine := strings.TrimSpace(string(xssh.MarshalAuthorizedKey(otherSigner.PublicKey())))
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.5"), Port: 2222}
	t.Setenv("SSH_KNOWN_HOSTS", filepath.Join(t.TempDir(), "none"))

	cb := hostKeyCallback(map[string]string{"git.kantor.co.id:2222": line})
	if err := cb("git.kantor.co.id:2222", addr, key); err != nil {
		t.Fatalf("confirmed key refused: %v", err)
	}
	cb = hostKeyCallback(map[string]string{"git.kantor.co.id:2222": otherLine})
	if err := cb("git.kantor.co.id:2222", addr, key); !apperr.Is(err, apperr.HostKeyChanged) {
		t.Fatalf("changed key accepted: %v", err)
	}
	cb = hostKeyCallback(nil)
	err := cb("git.kantor.co.id:2222", addr, key)
	if !apperr.Is(err, apperr.HostKeyUnknown) {
		t.Fatalf("unknown host accepted: %v", err)
	}
	if e := apperr.From(err); e.Params["key"] != line || e.Params["host"] != "git.kantor.co.id:2222" {
		t.Fatalf("params: %+v", e.Params)
	}
	// A pinned public host cannot be overridden by a stored key.
	cb = hostKeyCallback(map[string]string{"github.com": line})
	if err := cb("github.com:22", addr, key); !apperr.Is(err, apperr.HostKeyChanged) {
		t.Fatalf("github pin bypassed: %v", err)
	}
}

func TestGitErr(t *testing.T) {
	r, _ := ParseURL("https://git.kantor.co.id/a/b")
	for _, c := range []struct {
		err  error
		code apperr.Code
	}{
		{transport.ErrRepositoryNotFound, apperr.GitRepoNotFound},
		{transport.ErrAuthenticationRequired, apperr.GitAuthFailed},
		{transport.ErrEmptyRemoteRepository, apperr.GitEmptyRepo},
		{errors.New("tls: failed to verify certificate: x509: certificate signed by unknown authority"), apperr.GitTLSUntrusted},
		{&net.DNSError{Err: "no such host", Name: "git.kantor.co.id"}, apperr.GitUnreachable},
		{context.DeadlineExceeded, apperr.GitUnreachable},
		{errors.New("weird"), apperr.GitFailed},
	} {
		if err := gitErr(c.err, r); !apperr.Is(err, c.code) {
			t.Errorf("%v -> %v, want %s", c.err, err, c.code)
		}
	}
	if gitErr(nil, r) != nil {
		t.Error("nil")
	}
}

func TestSyncRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	if _, err := Sync(context.Background(), dir, "ext::sh -c id", "", Auth{}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("ext transport: %v", err)
	}
	if _, err := Sync(context.Background(), dir, "https://github.com/a/b", "--upload-pack=x", Auth{}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("branch injection: %v", err)
	}
	if _, err := Branches(context.Background(), "file:///etc", Auth{}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("file transport: %v", err)
	}
}
