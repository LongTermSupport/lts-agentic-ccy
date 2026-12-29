package agentbus

import (
	"errors"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A run a signal ended gave no status of its own.
func TestASignalledRunHasNoCommandStatus(t *testing.T) {
	t.Parallel()

	err := classify("x", &execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL})

	if ce, ok := errors.AsType[*CommandError](err); ok {
		t.Errorf("a signalled run is reported with status %d", ce.Code)
	}

	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Signal != syscall.SIGKILL {
		t.Errorf("the cause is lost: %v", err)
	}
}
