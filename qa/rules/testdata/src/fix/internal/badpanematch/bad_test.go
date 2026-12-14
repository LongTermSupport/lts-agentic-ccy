package badpanematch

import (
	"context"
	"strings"
	"testing"
)

// A test may assert on a pane's text.
func TestPane(t *testing.T) {
	pane, err := (&Tmux{}).CapturePane(context.Background(), "s", false)
	if err != nil || !strings.Contains(pane, "x") {
		t.Fatal("no")
	}
}
