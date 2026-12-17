package sshx

import (
	"bufio"
	"context"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"
)

var versionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ErrNoContainer means the app has no running container to read from.
var ErrNoContainer = fmt.Errorf("no running container")

// logsCommand finds the app's web container the way Kamal names it and
// follows its output. It only reads.
func logsCommand(service, version string, lines int) (string, error) {
	if !serviceNameRe.MatchString(service) {
		return "", fmt.Errorf("bad service name")
	}
	if version != "" && !versionRe.MatchString(version) {
		return "", fmt.Errorf("bad version")
	}
	if lines <= 0 || lines > 10000 {
		lines = 200
	}
	find := `docker ps --latest --quiet --filter 'label=service=` + service + `' --filter 'label=role=web' --filter status=running --filter status=restarting`
	cmd := `c=$(` + find
	if version != "" {
		cmd += ` --filter 'name=^` + service + `-web-` + version + `$'`
	}
	cmd += `); [ -z "$c" ] && c=$(` + find + `); [ -n "$c" ] || exit 64; exec docker logs --follow --tail ` + fmt.Sprint(lines) + ` "$c" 2>&1`
	return cmd, nil
}

// FollowLogs streams the app's container log over Hantra's own SSH
// connection, so the pinned host key is what gets checked. It returns when
// ctx is cancelled or the container stops.
func FollowLogs(ctx context.Context, c *ssh.Client, service, version string, lines int, onLine func(string)) error {
	cmd, err := logsCommand(service, version, lines)
	if err != nil {
		return err
	}
	sess, err := c.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	// A terminal makes the server stop docker logs when we hang up.
	if err := sess.RequestPty("dumb", 40, 200, ssh.TerminalModes{ssh.ECHO: 0}); err != nil {
		return err
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		return err
	}
	if err := sess.Start(cmd); err != nil {
		return err
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Signal(ssh.SIGTERM)
			_ = sess.Close()
		case <-stop:
		}
	}()
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		onLine(strings.TrimRight(sc.Text(), "\r"))
	}
	err = sess.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e, ok := err.(*ssh.ExitError); ok && e.ExitStatus() == 64 {
		return ErrNoContainer
	}
	return err
}

// AppVersions lists the versions of the app that still have a web
// container on the server, running or stopped. Kamal can roll back only to
// those; prune removes the rest. It only reads.
func AppVersions(c *ssh.Client, service string) ([]string, error) {
	if !serviceNameRe.MatchString(service) {
		return nil, fmt.Errorf("bad service name")
	}
	out, err := Run(c, `docker ps -a --filter 'label=service=`+service+`' --filter 'label=role=web' --format '{{.Names}}'`)
	if err != nil {
		return nil, err
	}
	return parseAppVersions(out, service), nil
}

func parseAppVersions(out, service string) []string {
	prefix := service + "-web-"
	vs := []string{}
	for _, name := range strings.Fields(out) {
		if v, ok := strings.CutPrefix(name, prefix); ok && versionRe.MatchString(v) {
			vs = append(vs, v)
		}
	}
	return vs
}
