package teamchatlaunch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// MinHostTeamchat is the oldest teamchat release host cc starts: an explicit floor, not the
// release ccy links, so an update of ccy alone does not stop a host whose teamchat still reads
// the seat store it writes. Raise it when the linked library writes what an older one refuses.
const MinHostTeamchat = "v0.1.68"

var errOldTeamchat = errors.New("the host's teamchat cannot be used")

var releaseTagLine = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// releaseNumbers is a release tag's three numbers, false for anything else.
func releaseNumbers(tag string) ([3]int, bool) {
	var n [3]int
	m := releaseTagLine.FindStringSubmatch(tag)
	if m == nil {
		return n, false
	}
	for i := range n {
		v, err := strconv.Atoi(m[i+1])
		if err != nil {
			return n, false
		}
		n[i] = v
	}
	return n, true
}

func older(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// HostTeamchatProbe reads what `teamchat --version` of the teamchat on PATH prints: its release
// tag, or "devel" where the build set none, then its source digest.
func HostTeamchatProbe(runner execx.Runner) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		res, err := runner.Run(ctx, execx.Cmd{Name: teamchatProgram, Args: []string{"--version"}})
		if err == nil && res.ExitCode != 0 {
			err = fmt.Errorf("`teamchat --version` exited %d: %s", res.ExitCode, res.Stderr)
		}
		return string(res.Stdout), err
	}
}

// JudgeHostTeamchat refuses a probed host teamchat older than MinHostTeamchat. A build with no
// release tag cannot be compared: it is not refused, and unversioned says so.
func JudgeHostTeamchat(out string, probeErr error) (unversioned bool, err error) {
	const fix = "; host cc needs " + MinHostTeamchat + " or newer: run play-teamchat.yml on this host"
	if probeErr != nil {
		return false, fmt.Errorf("%w: its version could not be read: %w%s", errOldTeamchat, probeErr, fix)
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return false, fmt.Errorf("%w: `teamchat --version` answered nothing%s", errOldTeamchat, fix)
	}
	if fields[0] == "devel" {
		return true, nil
	}
	have, ok := releaseNumbers(fields[0])
	floor, floorOK := releaseNumbers(MinHostTeamchat)
	if !ok || !floorOK {
		return false, fmt.Errorf("%w: `teamchat --version` answered %q%s", errOldTeamchat, strings.TrimSpace(out), fix)
	}
	if older(have, floor) {
		return false, fmt.Errorf("%w: it is %s%s", errOldTeamchat, fields[0], fix)
	}
	return false, nil
}

func (v *Verbs) checkHostTeamchat(ctx context.Context) error {
	unversioned, err := JudgeHostTeamchat(v.HostTeamchat(ctx))
	if err != nil || !unversioned {
		return err
	}
	_, err = fmt.Fprintf(v.Stderr, "ccy-teams: cc-run: this host's teamchat was built with no release tag, so it cannot be compared with %s.\n", MinHostTeamchat)
	return err
}
