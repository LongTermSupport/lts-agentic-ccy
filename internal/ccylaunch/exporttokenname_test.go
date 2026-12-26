package ccylaunch

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// issue 225: a word that is not a token name, such as a pasted token value, is refused by
// --export-token and repeated in nothing it prints.
func TestExportTokenNeverPrintsARefusedName(t *testing.T) {
	t.Parallel()

	for name, word := range map[string]string{
		"too long to be a name": strings.Repeat("Q", 90),
		"not a name's letters":  "Q7 pasted/word",
		"a dot in the word":     "Q7.pasted",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repoRun(t, []string{"work.2030-06-01.token"}, "--export-token", word)
			r.answered(t, term.ExitFailure)
			printed := r.stdout.String() + r.stderr.String()
			if strings.Contains(printed, word) {
				t.Fatalf("the refused word was printed: %q", printed)
			}
			mustContain(t, "stderr", r.stderr.String(), "No token found with that name")
		})
	}
}
