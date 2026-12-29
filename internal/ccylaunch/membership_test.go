package ccylaunch

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// membershipArgs sources the launcher's membership library with the named session ccy's tmux
// would have started (empty for a plain terminal) and prints the container arguments it fills.
func membershipArgs(t *testing.T, session, canonical, noBus string) []string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), testbound.Wait)
	defer cancel()

	lib := filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "lib", "agent-bus-membership.bash")
	script := `set -euo pipefail
print_error() { echo "$*" >&2; }
ccy_tmux_current_session() { printf '%s' "$SESSION"; }
source "$LIB"
ccy_membership_args "$CANONICAL" "$NOBUS" container-A
printf '%s\n' "${CCY_SEAT_RUN_ARGS[@]}"`

	scriptFile := filepath.Join(t.TempDir(), "membership.bash")
	if err := os.WriteFile(scriptFile, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(ctx, "bash", scriptFile)
	cmd.Env = []string{
		"PATH=/usr/bin:/bin", "LIB=" + lib, "SESSION=" + session, "CANONICAL=" + canonical,
		"NOBUS=" + noBus, "XDG_RUNTIME_DIR=" + t.TempDir(),
	}

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("ccy_membership_args: %v\n%s", err, stderr.String())
	}

	return strings.Fields(stdout.String())
}

// The image has no agent team bus v1 kit, so a launch on no team that passes an empty v1
// membership (the read-only mount and PINGBUS_MEMBERSHIP=/run/ccy/membership) is refused at
// start. It must pass PINGBUS_MEMBERSHIP=off, whether ccy's tmux named the session or not.
func TestALaunchOnNoTeamPassesMembershipOffNamedOrNot(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ session, canonical, noBus string }{
		"named, no team":       {"ccy-project-B", "", "false"},
		"plain terminal":       {"", "", "false"},
		"named, --no-bus":      {"ccy-project-B", "", "true"},
		"plain, --no-bus only": {"", "", "true"},
	} {
		t.Run(name, func(t *testing.T) {
			args := membershipArgs(t, tc.session, tc.canonical, tc.noBus)

			joined := " " + strings.Join(args, " ") + " "
			if !strings.Contains(joined, " -e PINGBUS_MEMBERSHIP=off ") {
				t.Errorf("a launch on no team did not pass PINGBUS_MEMBERSHIP=off: %v", args)
			}

			if strings.Contains(joined, "/run/ccy/membership") {
				t.Errorf("a launch on no team mounts a v1 membership the image cannot read: %v", args)
			}

			if tc.session != "" && !strings.Contains(joined, " ccy-session="+tc.session+" ") {
				t.Errorf("a named session is not labelled: %v", args)
			}
		})
	}
}
