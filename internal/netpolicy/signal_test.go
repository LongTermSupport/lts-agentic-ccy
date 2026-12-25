package netpolicy

import (
	"context"
	"os"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed inspect does not say the container is gone, so its state stays.
func TestASignalledInspectKeepsTheState(t *testing.T) {
	t.Parallel()

	r := &execx.Fake{}
	r.OnFunc([]string{podman}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: podman, Code: -1, Signal: syscall.SIGKILL, Stderr: "no such object"}
	})

	dir := t.TempDir()
	err := App{Runner: r}.refreshOne(context.Background(), dir, "a")

	if _, statErr := os.Stat(dir); statErr != nil || err == nil {
		t.Errorf("after a signalled inspect: err %v, state %v", err, statErr)
	}
}
