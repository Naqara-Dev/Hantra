package sshx

import (
	"strings"
	"testing"
)

func TestLogsCommand(t *testing.T) {
	cmd, err := logsCommand("shop", "abc123", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"label=service=shop", "name=^shop-web-abc123$", "--tail 50", "exit 64"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("missing %q in %s", want, cmd)
		}
	}
	if cmd, _ := logsCommand("shop", "", 0); strings.Contains(cmd, "name=") || !strings.Contains(cmd, "--tail 200") {
		t.Fatalf("no version: %s", cmd)
	}
	for _, bad := range [][2]string{{"shop'; rm -rf /", ""}, {"shop", "v1'; reboot"}, {"Shop", ""}, {"", ""}, {"shop", "../x"}} {
		if _, err := logsCommand(bad[0], bad[1], 10); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestParseAppVersions(t *testing.T) {
	out := "shop-web-20261217180608\nshop-web-abc123_replaced_x\nshop-worker-111\nother-web-222\nshop-web-5b77e3d\n"
	got := parseAppVersions(out, "shop")
	if strings.Join(got, ",") != "20261217180608,abc123_replaced_x,5b77e3d" {
		t.Fatalf("got %v", got)
	}
}
