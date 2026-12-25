package ops

import (
	"context"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func killedPlay() error { return &execx.ExitError{Name: opsPlay, Code: -1, Signal: syscall.SIGKILL} }

// A killed play printed no reason of its own, and gave no status to quote.
func TestASignalledPlayIsSaidAsKilled(t *testing.T) {
	r := newOpsRig(t)
	r.fake.OnFunc([]string{opsPlay}, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, killedPlay() })

	err := r.ops.ApplyTeams(context.Background(), []string{"beta"})

	said := r.err.String()
	if err == nil || !strings.Contains(said, "SIGKILL") || strings.Contains(said, "(exit ") {
		t.Errorf("err %v, said %q", err, said)
	}
}

func TestASignalledChildIsSaidAsKilled(t *testing.T) {
	r := newOpsRig(t)

	code := r.ops.childExit(killedPlay())

	if said := r.err.String(); code != term.ExitFailure || !strings.Contains(said, "SIGKILL") {
		t.Errorf("status %d, said %q", code, said)
	}
}
