package seat

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

type killedGit struct{}

func (killedGit) TopLevel(context.Context, string) (string, error) {
	return "", &execx.ExitError{Name: "git", Code: -1, Signal: syscall.SIGKILL}
}

// A killed git says nothing about whether this is a checkout.
func TestASignalledGitIsNotANonCheckout(t *testing.T) {
	t.Parallel()

	_, err := Checkout(context.Background(), killedGit{}, "")
	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Signal != syscall.SIGKILL || strings.Contains(err.Error(), "not in a git checkout") {
		t.Errorf("a signalled git is reported as %v", err)
	}
}
