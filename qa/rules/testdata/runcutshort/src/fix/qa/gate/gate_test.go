package gate

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// A test reads the code of the run it is judging.
func TestCode(t *testing.T) {
	if (proc.Result{}).Code != 0 {
		t.Fatal()
	}
}
