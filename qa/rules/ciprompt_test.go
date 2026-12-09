package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A prompt on the non-interactive path is flagged: a read of os.Stdin and of the front's Stdin
// stream, in ci.go. The same read in the desktop's own file (front.go) and a write to the output
// stream are not.
func TestCIPathNoPrompt(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), CIPathNoPrompt, "ciprompt/internal/ccylaunch")
}
