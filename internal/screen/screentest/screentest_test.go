package screentest_test

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen/screentest"
)

// The pane a test uses for a running session must be one the reader takes as a normal screen, so
// a test of a restore that went well reads a pane Claude Code could have drawn.
func TestReadyIsANormalScreenWithTheBoxEmpty(t *testing.T) {
	if got := screen.Classify(screentest.Ready); got != screen.Normal {
		t.Fatalf("Classify(Ready) = %v, want Normal", got)
	}
	if got := screen.ClaudeState(screentest.Ready); got != screen.Ready {
		t.Fatalf("ClaudeState(Ready) = %v, want Ready", got)
	}
}
