package cmdmaintest

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/proc"
)

func TestMain(m *testing.M) { os.Exit(Main(m)) }

func TestRefusesClosedStdoutAcceptsAMainThatRefuses(t *testing.T) {
	RefusesClosedStdout(t, func() int {
		if cmdmain.RefuseClosedStdout() {
			return 2
		}
		return 0
	}, 2)
}

// The child's own code and stderr come back, with Main's closing line taken off.
func TestChildReturnsTheRunsCodeAndStderr(t *testing.T) {
	res := Child(t, ">/dev/null", func() int {
		fmt.Fprintln(os.Stderr, "from the child")
		return 5
	})
	if res.Code != 5 || res.Stderr != "from the child\n" {
		t.Fatalf("exit %d stderr %q", res.Code, res.Stderr)
	}
}

// A child cut short has no Exit, even when its closing line is there.
func TestAChildCutShortHasNoExit(t *testing.T) {
	res := proc.Result{Leftover: true, Stderr: childMark + "0\n"}
	if exit, err := exitOf(res); err == nil || !strings.Contains(err.Error(), "holding its output") {
		t.Fatalf("%+v, %v", exit, err)
	}
}

func TestWritesReportWithModeTellsTheTwoWritersApart(t *testing.T) {
	WritesReportWithMode(t, cmdmain.WriteReport, 0o644)
	WritesReportWithMode(t, cmdmain.WriteReportPrivate, 0o600)
}
