package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A launcher test that does not call t.Parallel is flagged, a subtest's call included; the one
// the table names, TestMain and a helper are not.
func TestLauncherSerialTest(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), LauncherSerialTest, "serialtest/internal/ccylaunch")
}
