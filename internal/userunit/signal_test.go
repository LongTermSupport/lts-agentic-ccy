package userunit

import (
	"context"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// killedAfterPrinting gives output and a signal at once, as a real run can; execx.Fake drops the
// output of a rule that returns an error.
type killedAfterPrinting struct{}

func (killedAfterPrinting) Run(context.Context, execx.Cmd) (execx.Result, error) {
	return execx.Result{Stdout: []byte("disabled\n")}, &execx.ExitError{Name: systemctlBin, Code: -1, Signal: syscall.SIGKILL}
}

// A killed systemctl answered nothing, whatever it had printed.
func TestASignalledSystemctlGivesNoAnswer(t *testing.T) {
	t.Parallel()

	got, err := Installer{Runner: killedAfterPrinting{}, Main: "a.service"}.answer(context.Background(), "is-enabled")
	if err == nil {
		t.Errorf("a signalled systemctl answered %q", got)
	}
}
