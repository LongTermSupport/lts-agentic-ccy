package lxcfreeze

import (
	"context"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// sudo's own failure shares the status of a command's plain no, and is told apart by its words.
func TestSudosOwnFailureIsFatal(t *testing.T) {
	t.Parallel()

	f := &execx.Fake{}
	f.On(nil, execx.Result{ExitCode: 1, Stderr: []byte("sudo: unable to execute lxc-info: Permission denied\n")})

	_, ok, err := newEngine(f).probe(context.Background(), "lxc-info")
	if err == nil {
		t.Errorf("sudo's own failure gave ok=%t with no error", ok)
	}
}

// A killed query gave no answer, which is not an empty one.
func TestASignalledQueryIsFatal(t *testing.T) {
	t.Parallel()

	f := &execx.Fake{}
	f.OnFunc(nil, func(c execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: c.Name, Code: -1, Signal: syscall.SIGKILL}
	})

	_, ok, err := newEngine(f).probe(context.Background(), "lxc-info")
	if err == nil {
		t.Errorf("a signalled query gave ok=%t with no error", ok)
	}
}
