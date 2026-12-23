package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A Stat or Lstat whose error is read only as nil, or dropped, takes a path it could not look at
// for one that is not there (issue 212): the defect, through os, an *os.Root and fs.Stat, and an
// error reassigned before it is read. An error returned, wrapped, tested for absence, handed on,
// stored, or the named result of the function is not, nor is a test file.
func TestStatErrorIsAbsence(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), StatErrorIsAbsence, "staterr/internal/look")
}
