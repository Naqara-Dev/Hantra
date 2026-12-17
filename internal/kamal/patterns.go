package kamal

import (
	"regexp"

	"hantra/internal/apperr"
)

// Deploy stages, in order. The UI translates the keys.
const (
	StagePrepare = "prepare"
	StageBuild   = "build"
	StagePush    = "push"
	StageRun     = "run"
	StageHealth  = "health"
	StageDone    = "done"
)

var Stages = []string{StagePrepare, StageBuild, StagePush, StageRun, StageHealth, StageDone}

// The patterns below were written against Kamal 2.12 output. Keep them
// in this one file: when Kamal changes its wording, only this file and
// testdata/logs need updating. Matching is done on ANSI stripped lines.

type stagePattern struct {
	stage string
	re    *regexp.Regexp
}

var stagePatterns = []stagePattern{
	{StageBuild, regexp.MustCompile(`(?i)^Build and push app image|docker buildx build|Building image`)},
	{StagePush, regexp.MustCompile(`(?i)pushing layers|exporting manifest|docker (image )?pull |Pull app image|Running docker tag`)},
	{StageRun, regexp.MustCompile(`(?i)^Ensure kamal-proxy is running|^Start container with version|docker run --detach|^Detect stale containers`)},
	{StageHealth, regexp.MustCompile(`(?i)kamal-proxy deploy|readiness delay|healthcheck|Waiting for .* to become healthy`)},
	{StageDone, regexp.MustCompile(`(?i)Finished all in`)},
}

// StageFor returns the stage a line announces, or "".
func StageFor(line string) string {
	for _, p := range stagePatterns {
		if p.re.MatchString(line) {
			return p.stage
		}
	}
	return ""
}

type errorPattern struct {
	code apperr.Code
	re   *regexp.Regexp
}

// Order matters: the first match wins, so specific causes come before
// generic ones like BUILD_FAILED.
var errorPatterns = []errorPattern{
	{apperr.HostKeyChanged, regexp.MustCompile(`HostKeyMismatch|REMOTE HOST IDENTIFICATION HAS CHANGED`)},
	{apperr.SSHAuthFailed, regexp.MustCompile(`Net::SSH::AuthenticationFailed|Authentication failed for user`)},
	{apperr.SSHUnreachable, regexp.MustCompile(`Errno::ECONNREFUSED|Errno::ETIMEDOUT|Errno::EHOSTUNREACH|Net::SSH::ConnectionTimeout|Net::SSH::Disconnect|getaddrinfo`)},
	{apperr.DockerNotRunning, regexp.MustCompile(`Cannot connect to the Docker daemon`)},
	{apperr.DiskFull, regexp.MustCompile(`(?i)no space left on device`)},
	{apperr.ArchMismatch, regexp.MustCompile(`(?i)exec format error|does not match the detected host platform|no matching manifest for`)},
	{apperr.PortInUse, regexp.MustCompile(`(?i)address already in use|port is already allocated|Bind for 0\.0\.0\.0:(80|443) failed`)},
	{apperr.DeployLocked, regexp.MustCompile(`(?i)deploy lock (found|already)|Lock failed|lock is held`)},
	{apperr.HealthcheckFailed, regexp.MustCompile(`(?i)target failed to become healthy|not healthy|health ?check.*(failed|timed out)|container .* exited|Deploy timed out`)},
	{apperr.BuildFailed, regexp.MustCompile(`(?i)ERROR: failed to (solve|build)|failed to compute cache key|did not complete successfully: exit code`)},
}

// ErrorFor returns the error code a line points at, or "".
func ErrorFor(line string) apperr.Code {
	for _, p := range errorPatterns {
		if p.re.MatchString(line) {
			return p.code
		}
	}
	return ""
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func StripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }
