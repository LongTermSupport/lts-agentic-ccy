package sessions

import (
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func TestASignalledSignalCommandIsSaidAsKilled(t *testing.T) {
	t.Parallel()

	got := signalFailure(&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL})
	if !strings.Contains(got, "SIGKILL") {
		t.Errorf("a signalled command is said as %q", got)
	}
}
