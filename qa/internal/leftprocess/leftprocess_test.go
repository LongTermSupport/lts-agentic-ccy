package leftprocess

import (
	"context"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// The stand-in exits 0 and the runner still reports the run as cut short.
func TestLeaveAProcessMakesARunThatIsNotClean(t *testing.T) {
	LeaveAProcess(t, "git")

	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != 0 || !res.Leftover || res.CutShort() == nil {
		t.Fatalf("%+v: want exit 0 with a process left", res)
	}
}
