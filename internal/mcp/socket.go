package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// SocketName is the file in the data folder the app listens on.
const SocketName = "mcp.sock"

// Listen opens the unix socket readable only by this user. A stale socket
// from a crashed run is replaced; a live one means another Hantra is up.
func Listen(dataDir string) (net.Listener, error) {
	path := filepath.Join(dataDir, SocketName)
	if c, err := net.DialTimeout("unix", path, 300*time.Millisecond); err == nil {
		c.Close()
		return nil, errors.New("another Hantra is already serving MCP")
	}
	_ = os.Remove(path)
	old := umask(0o177)
	l, err := net.Listen("unix", path)
	umask(old)
	if err != nil {
		return nil, err
	}
	// On Windows the mode is ignored; the socket inherits the user-only ACL
	// of the data folder under %APPDATA%.
	_ = os.Chmod(path, 0o600)
	return l, nil
}

// Accept serves sessions until the listener closes.
func Accept(ctx context.Context, l net.Listener, api API, version string) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			_ = NewSession(api, version).Serve(cctx, conn, conn)
		}()
	}
}

// Bridge is `hantra mcp`: it connects stdin/stdout to the running app. When
// the app is not running it calls launch once and waits for the socket.
// If it still cannot connect it answers every request with a clear error
// so the assistant can tell the user what to do.
func Bridge(dataDir string, stdin io.Reader, stdout io.Writer, launch func() error) error {
	path := filepath.Join(dataDir, SocketName)
	conn, err := net.Dial("unix", path)
	if err != nil && launch != nil && launch() == nil {
		for i := 0; i < 40 && err != nil; i++ {
			time.Sleep(250 * time.Millisecond)
			conn, err = net.Dial("unix", path)
		}
	}
	if err != nil {
		return refuse(stdin, stdout)
	}
	defer conn.Close()
	done := make(chan error, 2)
	go func() { _, e := io.Copy(conn, stdin); done <- e }()
	go func() { _, e := io.Copy(stdout, conn); done <- e }()
	return <-done
}

const notRunning = "Hantra is not running or assistant access is turned off. Open Hantra and turn it on in Settings, AI assistant access."

func refuse(stdin io.Reader, stdout io.Writer) error {
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var req request
		if json.Unmarshal(sc.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue
		}
		b := encode(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32000, Message: notRunning}})
		if _, err := stdout.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return sc.Err()
}
