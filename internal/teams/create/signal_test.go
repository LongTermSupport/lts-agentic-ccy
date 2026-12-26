package create

import (
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed lookup says nothing about the name, whatever it had printed.
func TestASignalledLookupIsNotNotFound(t *testing.T) {
	t.Parallel()

	if ghNotFound(&execx.ExitError{Name: "x", Code: -1, Signal: syscall.SIGKILL, Stderr: "(HTTP 404)"}) {
		t.Error("a signalled lookup reads as not found")
	}
}
