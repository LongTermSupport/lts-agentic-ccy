package screenwatch

import (
	"context"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed notice command refused nothing, and may have run.
func TestASignalledNoticeIsSaidAsKilled(t *testing.T) {
	t.Parallel()

	r := &execx.Fake{}
	r.OnFunc([]string{"teamchat"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "teamchat", Code: -1, Signal: syscall.SIGKILL}
	})

	err := NewTeamchatBus(r).Notify(context.Background(), Notice{})
	if err == nil || !strings.Contains(err.Error(), "SIGKILL") || strings.Contains(err.Error(), "was not run") {
		t.Errorf("a signalled notice is reported as %v", err)
	}
}
