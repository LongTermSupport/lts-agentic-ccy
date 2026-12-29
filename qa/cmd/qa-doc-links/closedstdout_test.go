package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/doclinks"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmaintest"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	refused := func() int { return run(nil) }
	cmdmaintest.RefusesClosedStdout(t, refused, doclinks.ExitCannotRun)
}
