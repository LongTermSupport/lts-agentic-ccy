package create

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed gh says nothing about its logins.
func TestASignalledGhIsNotALoggedOutOne(t *testing.T) {
	_, c := built(t)

	f := &execx.Fake{}
	f.OnFunc([]string{"gh"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "gh", Code: -1, Signal: syscall.SIGKILL}
	})

	c.Runner = f
	c.LookPath = func(string) (string, error) { return "/usr/bin/gh", nil }
	c.term = c.NewTerm()

	err := c.needGh(context.Background())
	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Signal != syscall.SIGKILL {
		t.Errorf("a signalled gh is reported as %v", err)
	}
}
