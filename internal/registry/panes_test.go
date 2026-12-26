package registry

import (
	"fmt"
	"os"
	"testing"
)

// The tests here run the trampoline outside any tmux of their own. Run from a tmux pane it would
// mark that pane as ended, so the pane variable is taken out first.
func TestMain(m *testing.M) {
	if err := os.Unsetenv("TMUX_PANE"); err != nil {
		if _, printErr := fmt.Fprintln(os.Stderr, "unset TMUX_PANE:", err); printErr != nil {
			panic(printErr)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}
