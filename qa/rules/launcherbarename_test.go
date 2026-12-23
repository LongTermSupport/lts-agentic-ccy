package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixture holds the defect the rule was written for (the failover's usage read started
// "ccy"), the other ways to name a program (exec.Command, CommandContext, LookPath, a constant),
// the clean forms (the table's path, another program, "ccy" as an argument or a word that is no
// program) and a test file.
func TestLauncherBareName(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "launcherbarename")
	analysistest.Run(t, root, LauncherBareName, "fix/internal/tokenfailover")
}
