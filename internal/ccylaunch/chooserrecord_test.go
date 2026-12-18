package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The host launcher needs a terminal, so its token handling is held here as it is written, as the
// self-update's is (hostupdate_test.go); what each step does is tested in Go, in cc-token and
// ccy-sessions record-token (issue 225).
//
// An agent's command in a pane of ccy's tmux has no session of its own, and must not answer the
// chooser for a person: it is refused with 78 before the chooser is run. A token a person did
// choose goes into the seat's record by its file, after the choice and only for the pane's own
// launcher (a --token launch holds the name already), and a record that fails stops the start.
func TestTheHostLauncherRefusesTheChooserToACommandInAPaneAndRecordsAChoice(t *testing.T) {
	text := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc"))

	chooser := strings.Index(text, `select_token "$TOKEN_DIR" "host"`)
	message := strings.Index(text, "the token chooser is a person's to answer")
	record := strings.Index(text, "/var/local/claude-code/cc-token record ")

	if chooser < 0 || message < 0 || record < 0 {
		t.Fatalf("cc lost a step: chooser at %d, refusal message at %d, record at %d", chooser, message, record)
	}

	if !strings.Contains(text[message:message+400], "exit 78") {
		t.Error("the chooser refusal does not end the start with exit 78")
	}

	if message > chooser {
		t.Error("cc runs the token chooser before it refuses a command started inside a ccy pane")
	}

	if record < chooser {
		t.Error("cc records a token before one is chosen")
	}

	refuses := text[strings.LastIndex(text[:message], "if [["):message]
	for _, want := range []string{`"$CCY_TMUX_SOCKET"`, `-z "$(ccy_tmux_current_session)"`} {
		if !strings.Contains(refuses, want) {
			t.Errorf("the chooser refusal does not test %s:\n%s", want, refuses)
		}
	}

	line := text[strings.LastIndex(text[:record], "\n")+1 : record+strings.Index(text[record:], "\n")]
	guard := text[strings.LastIndex(text[:record], "if "):record]
	for _, want := range []string{`-z "$CC_TOKEN_NAME"`, `-n "$(ccy_tmux_current_session)"`} {
		if !strings.Contains(guard, want) {
			t.Errorf("the record step does not test %s:\n%s", want, guard)
		}
	}

	if !strings.Contains(line, `"$SELECTED_TOKEN" || exit 1`) {
		t.Errorf("the record step does not pass the chosen file and stop the start when it fails: %q", line)
	}
}
