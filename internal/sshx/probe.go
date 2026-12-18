package sshx

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

type ServerInfo struct {
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	RAMMB         int    `json:"ramMb"`
	DiskFreeMB    int    `json:"diskFreeMb"`
	DiskTotalMB   int    `json:"diskTotalMb"`
	DockerVersion string `json:"dockerVersion"`
	IsRoot        bool   `json:"isRoot"`
	InDockerGroup bool   `json:"inDockerGroup"`
	// Filled by the extended probe. ProxyRunning is true when kamal-proxy
	// is up; DockerAccess is false when docker exists but this user may not
	// talk to it. Port80/Port443 report a listener on that port.
	ProxyRunning bool `json:"proxyRunning"`
	DockerAccess bool `json:"dockerAccess"`
	Port80       bool `json:"port80"`
	Port443      bool `json:"port443"`
	HasCurl      bool `json:"hasCurl"`
	// Listening holds every TCP port with a listener. Web says who holds
	// ports 80 and 443 when it isn't kamal-proxy.
	Listening []string `json:"listening"`
	Web       WebInfo  `json:"web"`
}

const marker = "::hantra::"

// probeScript only reads. Each section is separated by a marker line.
const probeScript = `uname -m; echo ` + marker + `; cat /etc/os-release 2>/dev/null; echo ` + marker +
	`; df -Pm / 2>/dev/null; echo ` + marker + `; free -m 2>/dev/null; echo ` + marker +
	`; docker --version 2>/dev/null; echo ` + marker + `; id -u; echo ` + marker + `; id -nG 2>/dev/null; echo ` + marker +
	`; docker ps --filter name=kamal-proxy --format '{{.Names}}' 2>/dev/null && echo ok; echo ` + marker +
	`; (ss -Hltn 2>/dev/null || netstat -ltn 2>/dev/null) | awk '{print $4}'; echo ` + marker +
	`; command -v curl >/dev/null 2>&1 && echo yes; echo ` + marker + `; ` + webScript

// Probe runs read only commands and parses the result.
func Probe(c *ssh.Client) (*ServerInfo, error) {
	out, err := Run(c, probeScript)
	if err != nil && out == "" {
		return nil, err
	}
	return ParseProbe(out), nil
}

func ParseProbe(out string) *ServerInfo {
	parts := strings.Split(out, marker)
	get := func(i int) string {
		if i < len(parts) {
			return strings.TrimSpace(parts[i])
		}
		return ""
	}
	info := &ServerInfo{}
	info.Arch = NormalizeArch(get(0))
	info.OS = parseOSRelease(get(1))
	info.DiskTotalMB, info.DiskFreeMB = parseDF(get(2))
	info.RAMMB = parseFree(get(3))
	info.DockerVersion = parseDocker(get(4))
	info.IsRoot = get(5) == "0"
	for _, g := range strings.Fields(get(6)) {
		if g == "docker" {
			info.InDockerGroup = true
		}
	}
	ps := strings.Fields(get(7))
	info.DockerAccess = len(ps) > 0 && ps[len(ps)-1] == "ok"
	for _, n := range ps {
		if n == "kamal-proxy" {
			info.ProxyRunning = true
		}
	}
	info.Port80, info.Port443 = parseListen(get(8))
	info.Listening = listeningPorts(get(8))
	info.HasCurl = get(9) == "yes"
	info.Web = parseWeb(get(10), get(11), get(12), get(13))
	return info
}

func NormalizeArch(m string) string {
	switch strings.TrimSpace(m) {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		// Shown to the user, never written into config: keep it short and plain.
		m = strings.TrimSpace(m)
		if len(m) > 16 || strings.Trim(m, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			return ""
		}
		return m
	}
}

func parseOSRelease(s string) string {
	vals := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			vals[k] = strings.Trim(v, `"'`)
		}
	}
	if v := vals["PRETTY_NAME"]; v != "" {
		return v
	}
	return strings.TrimSpace(vals["NAME"] + " " + vals["VERSION_ID"])
}

func parseDF(s string) (total, free int) {
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return 0, 0
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return 0, 0
	}
	total, _ = strconv.Atoi(f[1])
	free, _ = strconv.Atoi(f[3])
	return
}

func parseFree(s string) int {
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && strings.HasPrefix(f[0], "Mem") {
			n, _ := strconv.Atoi(f[1])
			return n
		}
	}
	return 0
}

func parseDocker(s string) string {
	// "Docker version 27.3.1, build ce12230"
	s = strings.TrimPrefix(strings.TrimSpace(s), "Docker version ")
	v, _, _ := strings.Cut(s, ",")
	return strings.TrimSpace(v)
}

// parseListen reads local addresses such as "0.0.0.0:80", "[::]:443" or
// "*:80" and reports whether ports 80 and 443 are taken.
func parseListen(s string) (p80, p443 bool) {
	for _, f := range strings.Fields(s) {
		i := strings.LastIndexAny(f, ":.")
		if i < 0 {
			continue
		}
		switch f[i+1:] {
		case "80":
			p80 = true
		case "443":
			p443 = true
		}
	}
	return
}

// listeningPorts returns the distinct port numbers in a list of local
// addresses.
func listeningPorts(s string) []string {
	out := []string{}
	for _, f := range strings.Fields(s) {
		i := strings.LastIndexAny(f, ":.")
		if i < 0 || i == len(f)-1 {
			continue
		}
		p := f[i+1:]
		if _, err := strconv.Atoi(p); err == nil && !contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Listens reports whether some program listens on the port.
func (i *ServerInfo) Listens(port int) bool {
	return contains(i.Listening, strconv.Itoa(port))
}

var serviceNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ServiceInUse reports whether any container on the server carries the
// Kamal label service=<name>. Kamal would treat those containers as the
// same app and replace them. It only reads.
func ServiceInUse(c *ssh.Client, service string) (bool, error) {
	if !serviceNameRe.MatchString(service) {
		return false, fmt.Errorf("bad service name")
	}
	out, err := Run(c, `docker ps -aq --filter 'label=service=`+service+`' | head -n 1`)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}
