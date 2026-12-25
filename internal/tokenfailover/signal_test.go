package tokenfailover

import (
	"context"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// What a killed send had printed is part of its error once, not added again as its refusal.
func TestASignalledMessageIsNotSaidAsARefusal(t *testing.T) {
	t.Parallel()

	f := &execx.Fake{}
	f.OnFunc([]string{"teamchat"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "teamchat", Code: -1, Signal: syscall.SIGKILL, Stderr: "partial words"}
	})

	r := &runner{deps: Deps{Runner: f}, ctx: context.Background(), st: newState(t)}

	err := r.tellCoordinator(&view{l: listed{name: "a"}}, 0)
	if err == nil || strings.Count(err.Error(), "partial words") > 1 {
		t.Errorf("a signalled send is reported as %v", err)
	}
}
