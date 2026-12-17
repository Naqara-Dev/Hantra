package source

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	xssh "golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
	"hantra/internal/validate"
)

// Auth describes how to reach a repo. Secrets stay in memory: go-git never
// writes them to .git/config or the remote URL.
type Auth struct {
	Kind       string // "" | token | ssh_key
	Username   string
	Token      string
	PrivateKey string
	// CABundle is an extra PEM CA for company git servers with a private CA.
	CABundle []byte
	// HostKeys are SSH host keys the user confirmed, keyed by HostKeyID.
	HostKeys map[string]string
}

func (a Auth) method() (transport.AuthMethod, error) {
	switch a.Kind {
	case "token":
		user := a.Username
		if user == "" {
			user = "x-access-token"
		}
		return &http.BasicAuth{Username: user, Password: a.Token}, nil
	case "ssh_key":
		keys, err := gitssh.NewPublicKeys("git", []byte(a.PrivateKey), "")
		if err != nil {
			return nil, apperr.Wrap(apperr.KeyInvalid, err)
		}
		return &pinnedKeys{PublicKeys: keys, extra: a.HostKeys}, nil
	}
	return nil, nil
}

// methodFor picks the auth for a parsed remote and refuses combinations
// that would leak a secret.
func (a Auth) methodFor(r validate.Repo, user string) (transport.AuthMethod, error) {
	switch {
	case a.Kind == "token" && r.Scheme == "ssh":
		return nil, validate.Fail("gitCredRef", "credKind")
	case a.Kind == "token" && r.Scheme == "http":
		return nil, validate.Fail("gitUrl", validate.InsecureToken)
	case a.Kind == "ssh_key" && r.Scheme != "ssh":
		return nil, validate.Fail("gitCredRef", "credKind")
	case a.Kind == "" && r.Scheme == "ssh":
		// SSH always needs a key; without one the error is an auth failure.
		return nil, apperr.New(apperr.GitAuthFailed, "host", r.HostPort(), "reason", "needsKey")
	}
	m, err := a.method()
	if pk, ok := m.(*pinnedKeys); ok && user != "" {
		pk.User = user
	}
	return m, err
}

// HostKeyID is how a git SSH host is keyed: "host", or "host:port" when the
// port is not 22.
func HostKeyID(hostport string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return strings.ToLower(hostport)
	}
	host = strings.ToLower(host)
	if port == "" || port == "22" {
		return host
	}
	return net.JoinHostPort(host, port)
}

// Host keys of the big git hosts, pinned so a first clone over SSH is
// never trust on first use.
var pinnedHostKeys = map[string]string{
	"github.com":    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl",
	"gitlab.com":    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf",
	"bitbucket.org": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIIazEu89wgQZ4bqs3d63QSMzYVa0MuJ2e2gKTKqu+UUO",
}

type pinnedKeys struct {
	*gitssh.PublicKeys
	extra map[string]string
}

func (p *pinnedKeys) ClientConfig() (*xssh.ClientConfig, error) {
	cfg, err := p.PublicKeys.ClientConfig()
	if err != nil {
		return nil, err
	}
	cfg.HostKeyCallback = hostKeyCallback(p.extra)
	return cfg, nil
}

func sameKey(line string, key xssh.PublicKey) (parsed bool, same bool) {
	want, _, _, _, err := xssh.ParseAuthorizedKey([]byte(line))
	if err != nil || want == nil {
		return false, false
	}
	return true, bytes.Equal(want.Marshal(), key.Marshal())
}

// hostKeyCallback checks built in pins, then keys the user confirmed, then
// ~/.ssh/known_hosts. Anything else asks the user (HOST_KEY_UNKNOWN), and a
// changed key is refused (HOST_KEY_CHANGED).
func hostKeyCallback(extra map[string]string) xssh.HostKeyCallback {
	known, _ := gitssh.NewKnownHostsCallback()
	return func(hostname string, remote net.Addr, key xssh.PublicKey) error {
		id := HostKeyID(hostname)
		line := strings.TrimSpace(string(xssh.MarshalAuthorizedKey(key)))
		params := []string{"host", id, "fingerprint", xssh.FingerprintSHA256(key), "key", line}
		if pin, ok := pinnedHostKeys[id]; ok {
			if _, same := sameKey(pin, key); same {
				return nil
			}
			return apperr.New(apperr.HostKeyChanged, params...)
		}
		if pin, ok := extra[id]; ok {
			if _, same := sameKey(pin, key); same {
				return nil
			}
			return apperr.New(apperr.HostKeyChanged, params...)
		}
		if known != nil {
			if err := known(hostname, remote, key); err == nil {
				return nil
			}
		}
		return apperr.New(apperr.HostKeyUnknown, append(params, "git", "1")...)
	}
}

// ScanGitHostKey connects to an SSH git host just far enough to read its
// host key, so the user can confirm it.
func ScanGitHostKey(ctx context.Context, hostport string) (key, fingerprint string, err error) {
	var got xssh.PublicKey
	cfg := &xssh.ClientConfig{
		User: "git",
		HostKeyCallback: func(_ string, _ net.Addr, k xssh.PublicKey) error {
			got = k
			return errors.New("stop")
		},
		Timeout: 10 * time.Second,
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", hostport)
	if err != nil {
		return "", "", apperr.Wrap(apperr.GitUnreachable, err, "host", HostKeyID(hostport))
	}
	defer conn.Close()
	_, _, _, _ = xssh.NewClientConn(conn, hostport, cfg)
	if got == nil {
		return "", "", apperr.New(apperr.GitUnreachable, "host", HostKeyID(hostport))
	}
	return strings.TrimSpace(string(xssh.MarshalAuthorizedKey(got))), xssh.FingerprintSHA256(got), nil
}

// ParseURL validates a remote (see validate.RepoURL).
func ParseURL(raw string) (validate.Repo, error) { return validate.RepoURL("gitUrl", raw) }

// CleanURL returns the remote without credentials, or an error.
func CleanURL(raw string) (string, error) {
	r, err := ParseURL(raw)
	return r.URL, err
}

// HostOf returns "host" or "host:port" for a remote, or "".
func HostOf(raw string) string {
	r, err := ParseURL(raw)
	if err != nil {
		return ""
	}
	return r.HostPort()
}

func IsSSHURL(raw string) bool {
	r, err := ParseURL(raw)
	return err == nil && r.Scheme == "ssh"
}

func sshUser(r validate.Repo) string {
	if i := strings.Index(r.URL, "@"); i > 0 && r.Scheme == "ssh" {
		u := r.URL
		if j := strings.Index(u, "://"); j >= 0 {
			u = u[j+3:]
			i = strings.Index(u, "@")
		}
		if i > 0 {
			return u[:i]
		}
	}
	return ""
}

func gitErr(err error, r validate.Repo) error {
	if err == nil || errors.Is(err, git.NoErrAlreadyUpToDate) {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae
	}
	host := r.HostPort()
	msg := strings.ToLower(err.Error())
	var x509Unknown x509.UnknownAuthorityError
	var x509Host x509.HostnameError
	var dnsErr *net.DNSError
	var opErr *net.OpError
	switch {
	case errors.Is(err, transport.ErrEmptyRemoteRepository):
		return apperr.Wrap(apperr.GitEmptyRepo, err)
	case errors.Is(err, transport.ErrRepositoryNotFound):
		return apperr.Wrap(apperr.GitRepoNotFound, err, "host", host)
	case errors.Is(err, transport.ErrAuthenticationRequired) || errors.Is(err, transport.ErrAuthorizationFailed) ||
		strings.Contains(msg, "unable to authenticate") || strings.Contains(msg, "permission denied"):
		return apperr.Wrap(apperr.GitAuthFailed, err, "host", host)
	case errors.As(err, &x509Unknown) || errors.As(err, &x509Host) || strings.Contains(msg, "x509:") || strings.Contains(msg, "certificate"):
		return apperr.Wrap(apperr.GitTLSUntrusted, err, "host", host)
	case errors.As(err, &dnsErr) || errors.As(err, &opErr) || errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(msg, "no such host") || strings.Contains(msg, "connection refused") || strings.Contains(msg, "i/o timeout"):
		return apperr.Wrap(apperr.GitUnreachable, err, "host", host)
	case errors.Is(err, context.Canceled):
		return apperr.Wrap(apperr.DeployCancelled, err)
	}
	return apperr.Wrap(apperr.GitFailed, err, "host", host)
}

// Sync clones the repo into dir, or fetches and checks out the branch
// when it is already there. It returns the checked out commit.
func Sync(ctx context.Context, dir, rawURL, branch string, auth Auth) (string, error) {
	r, err := ParseURL(rawURL)
	if err != nil {
		return "", err
	}
	if branch, err = validate.Branch("gitBranch", branch); err != nil {
		return "", err
	}
	u := r.URL
	am, err := auth.methodFor(r, sshUser(r))
	if err != nil {
		return "", err
	}
	gitErr := func(err error) error { return gitErr(err, r) }
	repo, err := git.PlainOpen(dir)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		_ = os.RemoveAll(dir)
		opts := &git.CloneOptions{URL: u, Auth: am, Depth: 0, CABundle: auth.CABundle}
		if branch != "" {
			opts.ReferenceName = plumbing.NewBranchReferenceName(branch)
			opts.SingleBranch = true
		}
		repo, err = git.PlainCloneContext(ctx, dir, false, opts)
		if err != nil {
			_ = os.RemoveAll(dir)
			if branch != "" && errors.Is(err, plumbing.ErrReferenceNotFound) {
				return "", apperr.Wrap(apperr.GitBranchNotFound, err, "branch", branch)
			}
			return "", gitErr(err)
		}
	} else if err != nil {
		return "", gitErr(err)
	} else {
		ref := "+refs/heads/*:refs/remotes/origin/*"
		err = repo.FetchContext(ctx, &git.FetchOptions{RemoteName: "origin", Auth: am, Force: true, RefSpecs: []config.RefSpec{config.RefSpec(ref)}, CABundle: auth.CABundle})
		if err := gitErr(err); err != nil {
			return "", err
		}
	}
	if branch == "" {
		head, err := repo.Head()
		if err != nil {
			return "", gitErr(err)
		}
		branch = head.Name().Short()
	}
	return checkoutRemote(repo, branch)
}

// checkoutRemote points the local branch at origin's copy and resets the
// worktree to it. go-git refuses a branch plus a hash unless the branch is
// being created, so an existing branch is checked out first and then reset.
func checkoutRemote(repo *git.Repository, branch string) (string, error) {
	remoteRef, err := repo.Reference(plumbing.NewRemoteReferenceName("origin", branch), true)
	if err != nil {
		return "", apperr.Wrap(apperr.GitBranchNotFound, err, "branch", branch)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return "", apperr.Wrap(apperr.GitFailed, err)
	}
	local := plumbing.NewBranchReferenceName(branch)
	if _, err := repo.Reference(local, false); err == nil {
		err = wt.Checkout(&git.CheckoutOptions{Branch: local, Force: true})
		if err != nil {
			return "", apperr.Wrap(apperr.GitFailed, err)
		}
	} else if err := wt.Checkout(&git.CheckoutOptions{Branch: local, Hash: remoteRef.Hash(), Create: true, Force: true}); err != nil {
		return "", apperr.Wrap(apperr.GitFailed, err)
	}
	if err := wt.Reset(&git.ResetOptions{Commit: remoteRef.Hash(), Mode: git.HardReset}); err != nil {
		return "", apperr.Wrap(apperr.GitFailed, err)
	}
	return remoteRef.Hash().String(), nil
}

// Branches lists remote branches without cloning (for the add project form).
func Branches(ctx context.Context, rawURL string, auth Auth) ([]string, error) {
	r, err := ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	am, err := auth.methodFor(r, sshUser(r))
	if err != nil {
		return nil, err
	}
	rem := git.NewRemote(nil, &config.RemoteConfig{Name: "origin", URLs: []string{r.URL}})
	refs, err := rem.ListContext(ctx, &git.ListOptions{Auth: am, CABundle: auth.CABundle})
	if err != nil {
		return nil, gitErr(err, r)
	}
	var out []string
	var head string
	for _, r := range refs {
		if r.Name().IsBranch() {
			out = append(out, r.Name().Short())
		}
		if r.Name() == plumbing.HEAD && r.Type() == plumbing.SymbolicReference {
			head = r.Target().Short()
		}
	}
	if head != "" {
		for i, b := range out {
			if b == head {
				out[0], out[i] = out[i], out[0]
			}
		}
	}
	return out, nil
}
