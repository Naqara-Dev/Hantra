package kamal

import (
	"bufio"
	"os"
	"path/filepath"
	"testing"

	"hantra/internal/apperr"
)

func scanLog(t *testing.T, name string) (stages []string, code apperr.Code) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "logs", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := StripANSI(sc.Text())
		if s := StageFor(line); s != "" && (len(stages) == 0 || stages[len(stages)-1] != s) {
			stages = append(stages, s)
		}
		if c := ErrorFor(line); c != "" && code == "" {
			code = c
		}
	}
	return
}

func TestSuccessStages(t *testing.T) {
	stages, code := scanLog(t, "success.log")
	if code != "" {
		t.Fatalf("unexpected error code %s", code)
	}
	want := []string{StageBuild, StagePush, StageRun, StageHealth, StageDone}
	// Stages may repeat; check the order of first appearance.
	idx := 0
	for _, s := range stages {
		if idx < len(want) && s == want[idx] {
			idx++
		}
	}
	if idx != len(want) {
		t.Fatalf("stages %v do not reach %v", stages, want)
	}
}

func TestErrorFixtures(t *testing.T) {
	cases := map[string]apperr.Code{
		"build_failed.log":       apperr.BuildFailed,
		"healthcheck_failed.log": apperr.HealthcheckFailed,
		"port_in_use.log":        apperr.PortInUse,
		"disk_full.log":          apperr.DiskFull,
		"arch_mismatch.log":      apperr.ArchMismatch,
		"deploy_locked.log":      apperr.DeployLocked,
		"ssh_auth_failed.log":    apperr.SSHAuthFailed,
		"ssh_unreachable.log":    apperr.SSHUnreachable,
		"docker_not_running.log": apperr.DockerNotRunning,
		"host_key_changed.log":   apperr.HostKeyChanged,
	}
	for file, want := range cases {
		if _, got := scanLog(t, file); got != want {
			t.Errorf("%s: got %q, want %q", file, got, want)
		}
	}
}

func TestStripANSI(t *testing.T) {
	if StripANSI("\x1b[32m  INFO\x1b[0m done") != "  INFO done" {
		t.Fatal("ansi not stripped")
	}
}
