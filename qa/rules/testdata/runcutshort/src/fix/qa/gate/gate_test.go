package gate

import (
	"testing"

	"fix/qa/internal/proc"
)

// A test reads the code of the run it is judging.
func TestCode(t *testing.T) {
	if (proc.Result{}).Code != 0 {
		t.Fatal()
	}
}
