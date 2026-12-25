package declare

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed helper gave no status of its own.
func TestASignalledHelperHasNoStatus(t *testing.T) {
	t.Parallel()

	r := &execx.Fake{}
	r.OnFunc([]string{"env"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "env", Code: -1, Signal: syscall.SIGKILL}
	})

	_, err := (&Client{Runner: r}).run(context.Background(), "list")
	if de, ok := errors.AsType[*Error](err); ok {
		t.Errorf("a signalled helper is reported with status %d", de.Code)
	}

	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Signal != syscall.SIGKILL {
		t.Errorf("the cause is lost: %v", err)
	}
}
