package engine

import (
	"context"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A run a signal ended gave no answer, whatever it had printed.
func TestASignalledRunIsNotAnAnswer(t *testing.T) {
	t.Parallel()

	killed := &execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL}
	res := execx.Result{Stderr: []byte("Error: no such image")}

	if !saysNoImage(res, &execx.ExitError{Name: "x", Code: 125}) {
		t.Fatal("the fixture's text is not read as a missing image")
	}

	if saysNoImage(res, killed) {
		t.Error("a signalled inspect reads as a missing image")
	}

	r := &execx.Fake{}
	r.OnFunc([]string{"getenforce"}, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, killed })

	if out, code, err := merged(context.Background(), r, execx.Cmd{Name: "getenforce"}); err == nil {
		t.Errorf("a signalled run gave %q and status %d with no error", out, code)
	}
}
