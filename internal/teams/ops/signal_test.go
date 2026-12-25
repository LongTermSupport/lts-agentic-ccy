package ops

import (
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestASignalledPlayHasNoStatusOfItsOwn(t *testing.T) {
	t.Parallel()

	got := playStatus(&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL})
	if got != int(term.ExitFailure) {
		t.Errorf("a signalled play gives status %d", got)
	}
}
