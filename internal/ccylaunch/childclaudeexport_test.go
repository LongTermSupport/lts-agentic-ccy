package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// ccy-start-claude installs the child-claude skill only when it inherits the mode.
func TestTheEntrypointExportsTheChildClaudeMode(t *testing.T) {
	t.Parallel()

	entrypoint := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "entrypoint.sh"))
	if !strings.Contains(entrypoint, "\n    export CCY_CHILD_CLAUDE\n") {
		t.Fatal("entrypoint.sh does not export CCY_CHILD_CLAUDE")
	}
}
