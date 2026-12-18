package sshx

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
)

type Target struct {
	Host string
	Port int
	User string
	// HostKey is the pinned host key in authorized_keys format. When empty
	// the connection fails with HOST_KEY_UNKNOWN carrying the fingerprint.
	HostKey  string
	Signer   ssh.Signer
	Password string
}

func (t Target) addr() string {
	port := t.Port
	if port == 0 {
		port = 22
	}
	return net.JoinHostPort(t.Host, strconv.Itoa(port))
}

// HostKeyInfo is what the UI shows for trust on first use.
type HostKeyInfo struct {
	Key         string `json:"key"`
	Fingerprint string `json:"fingerprint"`
	Algorithm   string `json:"algorithm"`
	// Software is what the SSH server calls itself, such as
	// "OpenSSH_9.6p1 Ubuntu-3ubuntu13.5". LatencyMs is the time to connect.
	Software  string `json:"software"`
	LatencyMs int    `json:"latencyMs"`
}

// bannerConn keeps the first line the server sends: its SSH version.
type bannerConn struct {
	net.Conn
	buf  []byte
	done bool
}

func (b *bannerConn) Read(p []byte) (int, error) {
	n, err := b.Conn.Read(p)
	if !b.done && n > 0 {
		b.buf = append(b.buf, p[:n]...)
		if i := bytes.IndexByte(b.buf, '\n'); i >= 0 || len(b.buf) > 512 {
			b.done = true
		}
	}
	return n, err
}

// software returns the version line without the protocol prefix, kept to
// plain printable text since it is shown as is.
func (b *bannerConn) software() string {
	for _, line := range strings.Split(string(b.buf), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "SSH-") {
			continue
		}
		if _, rest, ok := strings.Cut(strings.TrimPrefix(line, "SSH-"), "-"); ok {
			line = rest
		}
		line = strings.Map(func(r rune) rune {
			if r < 0x20 || r > 0x7e {
				return -1
			}
			return r
		}, line)
		if len(line) > 80 {
			line = line[:80]
		}
		return line
	}
	return ""
}

var errScanDone = errors.New("scan done")

// ScanHostKey connects just long enough to read the server's host key.
func ScanHostKey(ctx context.Context, host string, port int) (*HostKeyInfo, error) {
	var info *HostKeyInfo
	cfg := &ssh.ClientConfig{
		User: "hantra-probe",
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			info = keyInfo(key)
			return errScanDone
		},
		Timeout: 10 * time.Second,
	}
	start := time.Now()
	raw, err := dialTCP(ctx, Target{Host: host, Port: port}.addr())
	if err != nil {
		return nil, err
	}
	latency := int(time.Since(start).Milliseconds())
	conn := &bannerConn{Conn: raw}
	defer conn.Close()
	_, _, _, err = ssh.NewClientConn(conn, Target{Host: host, Port: port}.addr(), cfg)
	if info != nil {
		info.Software, info.LatencyMs = conn.software(), latency
		return info, nil
	}
	return nil, classify(err, host)
}

func keyInfo(key ssh.PublicKey) *HostKeyInfo {
	return &HostKeyInfo{
		Key:         strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))),
		Fingerprint: ssh.FingerprintSHA256(key),
		Algorithm:   key.Type(),
	}
}

func dialTCP(ctx context.Context, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		host, _, _ := net.SplitHostPort(addr)
		return nil, classify(err, host)
	}
	return conn, nil
}

// Dial opens an SSH client, verifying the pinned host key.
func Dial(ctx context.Context, t Target) (*ssh.Client, error) {
	var auths []ssh.AuthMethod
	if t.Signer != nil {
		auths = append(auths, ssh.PublicKeys(t.Signer))
	}
	if t.Password != "" {
		pw := t.Password
		auths = append(auths, ssh.Password(pw), ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			out := make([]string, len(qs))
			for i := range qs {
				out[i] = pw
			}
			return out, nil
		}))
	}
	var hostErr error
	cfg := &ssh.ClientConfig{
		User: t.User,
		Auth: auths,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			info := keyInfo(key)
			if t.HostKey == "" {
				hostErr = apperr.New(apperr.HostKeyUnknown, "fingerprint", info.Fingerprint, "key", info.Key)
				return hostErr
			}
			pinned, _, _, _, err := ssh.ParseAuthorizedKey([]byte(t.HostKey))
			if err != nil || !bytes.Equal(pinned.Marshal(), key.Marshal()) {
				hostErr = apperr.New(apperr.HostKeyChanged, "fingerprint", info.Fingerprint, "key", info.Key, "host", t.Host)
				return hostErr
			}
			return nil
		},
		Timeout: 15 * time.Second,
	}
	if t.HostKey != "" {
		if pinned, _, _, _, err := ssh.ParseAuthorizedKey([]byte(t.HostKey)); err == nil {
			cfg.HostKeyAlgorithms = []string{pinned.Type()}
			if pinned.Type() == ssh.KeyAlgoRSA {
				cfg.HostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
			}
		}
	}
	conn, err := dialTCP(ctx, t.addr())
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, t.addr(), cfg)
	if err != nil {
		conn.Close()
		if hostErr != nil {
			return nil, hostErr
		}
		return nil, classify(err, t.Host)
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func classify(err error, host string) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae
	}
	msg := err.Error()
	switch {
	// Type 51 is SSH_MSG_USERAUTH_FAILURE. Servers without PAM answer a
	// keyboard-interactive try with it, which x/crypto reports as an
	// unexpected message rather than a failed login.
	case strings.Contains(msg, "unable to authenticate"), strings.Contains(msg, "no supported methods remain"),
		strings.Contains(msg, "unexpected message type 51"):
		return apperr.Wrap(apperr.SSHAuthFailed, err, "host", host)
	default:
		return apperr.Wrap(apperr.SSHUnreachable, err, "host", host)
	}
}

// Run executes a command and returns stdout. stderr is included in the
// error on failure.
func Run(c *ssh.Client, cmd string) (string, error) {
	sess, err := c.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var out, errb bytes.Buffer
	sess.Stdout, sess.Stderr = &out, &errb
	if err := sess.Run(cmd); err != nil {
		return out.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

func validKeyLine(line string) bool {
	if strings.ContainsAny(line, "'\"\n\\`$") {
		return false
	}
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(parts[1])
	return err == nil
}

// InstallKey appends the public key to ~/.ssh/authorized_keys once, with
// safe permissions. A missing final newline is added first so the new key
// never joins the last existing line.
func InstallKey(c *ssh.Client, authorizedKey string) error {
	if !validKeyLine(authorizedKey) {
		return apperr.New(apperr.KeyInvalid)
	}
	_, err := Run(c, installKeyScript(authorizedKey))
	return err
}

func installKeyScript(key string) string {
	return `umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys || exit 1; ` +
		`f=~/.ssh/authorized_keys; grep -qxF '` + key + `' "$f" && exit 0; ` +
		`if [ -s "$f" ] && [ -n "$(tail -c 1 "$f")" ]; then printf '\n' >> "$f" || exit 1; fi; ` +
		`printf '%s\n' '` + key + `' >> "$f"`
}

// RemoveKey deletes the public key line from authorized_keys. The file is
// only replaced when the filtered copy was written in full, so a read or
// disk error can never leave the server without its other keys.
func RemoveKey(c *ssh.Client, authorizedKey string) error {
	if !validKeyLine(authorizedKey) {
		return apperr.New(apperr.KeyInvalid)
	}
	_, err := Run(c, removeKeyScript(authorizedKey))
	return err
}

func removeKeyScript(key string) string {
	return `f=~/.ssh/authorized_keys; [ -f "$f" ] || exit 0; grep -qxF '` + key + `' "$f" || exit 0; ` +
		`[ -L "$f" ] && { echo "authorized_keys is a link, left unchanged" >&2; exit 3; }; ` +
		`umask 077; t="$f.hantra.$$"; grep -vxF '` + key + `' "$f" > "$t"; rc=$?; ` +
		`if [ $rc -gt 1 ]; then rm -f "$t"; exit 2; fi; ` +
		`chmod 600 "$t" && mv -f "$t" "$f" || { rm -f "$t"; exit 2; }`
}
