package ccylaunch

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The host launcher needs a terminal, so its token handling is held here as it is written, as the
// self-update's is (hostupdate_test.go); what each step does is tested in Go, in cc-token and
// ccy-sessions record-token (issue 225).
//
// A command an agent starts in a pane of ccy's tmux is not that pane's launcher (it has no session
// name) and must not answer the chooser for a person: it is refused with 78 before the chooser is
// run. A token a person did choose goes into the seat's record by its file, after the choice, only
// for the pane's own launcher (a --token launch holds the name already), and a record that fails
// stops the start. Each is one `if` of exactly these lines, in this order.
func TestTheHostLauncherRefusesTheChooserToACommandInAPaneAndRecordsAChoice(t *testing.T) {
	t.Parallel()

	text := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc"))

	var lines []string
	for _, l := range strings.Split(text, "\n") {
		lines = append(lines, strings.TrimSpace(l))
	}

	at := func(want string) int {
		t.Helper()

		i := slices.Index(lines, want)
		if i < 0 {
			t.Fatalf("cc no longer has the line %q", want)
		}

		return i
	}

	refusalIf := at(`if [[ "${TMUX%%,*}" == */"$CCY_TMUX_SOCKET" ]] && [ -z "$(ccy_tmux_current_session)" ]; then`)
	chooser := at(`select_token "$TOKEN_DIR" "host" || select_token_rc=$?`)
	recordIf := at(`if [ -z "$CC_TOKEN_NAME" ] && [ -n "$(ccy_tmux_current_session)" ]; then`)

	if !strings.HasPrefix(lines[refusalIf+1], `print_error "the token chooser is a person's to answer`) ||
		!strings.HasPrefix(lines[refusalIf+2], "echo ") || lines[refusalIf+3] != "exit 78" || lines[refusalIf+4] != "fi" {
		t.Errorf("the chooser refusal is not an if that says why, says the way out and ends with exit 78:\n%s", strings.Join(lines[refusalIf:refusalIf+5], "\n"))
	}

	if refusalIf+4 >= chooser {
		t.Error("cc runs the token chooser before it refuses a command started inside a ccy pane")
	}

	record := `/var/local/claude-code/cc-token record "$(ccy_tmux_current_session)" "$SELECTED_TOKEN" || exit 1`
	if lines[recordIf+1] != record || lines[recordIf+2] != "fi" {
		t.Errorf("the record step is not one call that passes the chosen file and stops the start when it fails:\n%s", strings.Join(lines[recordIf:recordIf+3], "\n"))
	}

	if recordIf < chooser {
		t.Error("cc records a token before one is chosen")
	}
}
