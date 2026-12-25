package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// A launch re-runs itself inside a session on ccy's own tmux server, and a server that is
// already running gives the new pane only its own environment, not the caller's. So every
// variable the in-session launch reads as an escape hatch has to be put on the pane's command
// beside the other carried ones, or a host export of it does nothing (found on a host run: the
// skip the token-owner message advertises had no effect from a terminal). This pins the text of
// the carry only: it cannot show the variable reaches a pane, which needs a tmux server.
func TestTheTmuxStartCarriesTheEscapeHatchesTheSessionLaunchReads(t *testing.T) {
	t.Parallel()

	lib := fileText(t, filepath.Join(launcherDir(t), "lib", "tmux-session.bash"))

	for _, name := range []string{"CCY_SKIP_TOKEN_OWNER_CHECK"} {
		if !strings.Contains(lib, `env "`+name+`=$`+name+`"`) {
			t.Errorf("the tmux start does not carry %s onto the pane's command: a host export of it never reaches the launch inside the session", name)
		}
	}
}
