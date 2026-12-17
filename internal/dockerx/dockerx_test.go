package dockerx

import (
	"bufio"
	"strings"
	"testing"
)

func TestScanLinesCR(t *testing.T) {
	sc := bufio.NewScanner(strings.NewReader("a\r\nb\rc\nd"))
	sc.Split(ScanLinesCR)
	var got []string
	for sc.Scan() {
		got = append(got, sc.Text())
	}
	if strings.Join(got, "|") != "a|b|c|d" {
		t.Fatalf("got %v", got)
	}
}

func TestParseRegistryPort(t *testing.T) {
	cases := map[string]int{
		`{"5000/tcp":[{"HostIp":"127.0.0.1","HostPort":"5001"}]}`: 5001,
		`{"5000/tcp":[{"HostIp":"","HostPort":"5555"}]}`:          5555,
		`{}`:                             0,
		`null`:                           0,
		`{"5000/tcp":[{"HostPort":""}]}`: 0,
		`garbage`:                        0,
	}
	for in, want := range cases {
		if got := parseRegistryPort([]byte(in + "\n")); got != want {
			t.Errorf("%s: got %d, want %d", in, got, want)
		}
	}
}
