package main

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
)

// git is asked only about a top level (issue 308): the working directory of `go -C qa run` is
// below it, so the gate is given the root and refuses to guess one.
func TestRunRefusesARootBelowTheTopLevel(t *testing.T) {
	for _, args := range [][]string{{"--root", "."}, {}} {
		if code := run(args); code != imagebump.ExitCannotRun {
			t.Errorf("run(%q) from below the top level = %d", args, code)
		}
	}
}

func TestRunRefusesArgumentsItDoesNotTake(t *testing.T) {
	for _, args := range [][]string{{"--no-such"}, {"extra"}} {
		if code := run(args); code != imagebump.ExitCannotRun {
			t.Errorf("run(%q) = %d", args, code)
		}
	}
}
