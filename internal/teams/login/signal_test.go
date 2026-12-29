package login

import (
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// What a killed program had printed is not why it failed.
func TestASignalledRunIsSaidAsKilled(t *testing.T) {
	t.Parallel()

	got := execMessage(&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL, Stderr: "partial words"})
	if !strings.Contains(got, "SIGKILL") {
		t.Errorf("a signalled run is said as %q", got)
	}
}
