package tmuxccy

import (
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// What a killed tmux had printed is not its refusal.
func TestASignalledRunRefusedNothing(t *testing.T) {
	t.Parallel()

	got := stderrOf(&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL, Stderr: "no server running"})
	if got != "" {
		t.Errorf("a signalled run is read as refusing with %q", got)
	}
}
