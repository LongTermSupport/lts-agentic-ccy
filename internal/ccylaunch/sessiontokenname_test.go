package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The container is told the token's NAME, from the variable that is derived from the file name
// minus its expiry and suffix, never from the file path or the token itself.
func TestTheLauncherPassesTheTokenNameAndNeverTheFileOrValue(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "claude-yolo"))

	if got := strings.Count(launcher, `-e "CCY_SESSION_TOKEN_NAME=${TOKEN_NAME_FOR_CONFIG:-}"`); got != 1 {
		t.Errorf("the run passes the name %d times, want once", got)
	}

	if !strings.Contains(launcher, `TOKEN_NAME_FOR_CONFIG="${filename%.*.token}"`) {
		t.Error("the name is no longer the file name minus its expiry and suffix")
	}

	for _, bad := range []string{"CCY_SESSION_TOKEN_NAME=$SELECTED_TOKEN", "CCY_SESSION_TOKEN_NAME=$CLAUDE_OAUTH_TOKEN", "CCY_SESSION_TOKEN_NAME=${SELECTED_TOKEN", "CCY_SESSION_TOKEN_NAME=${CLAUDE_OAUTH_TOKEN"} {
		if strings.Contains(launcher, bad) {
			t.Errorf("the launcher passes %s", bad)
		}
	}
}
