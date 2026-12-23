package sessions

import (
	"bytes"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamchatlaunch"
	"github.com/LongTermSupport/lts-agentic-teamchat/seat"
)

// The verbs TeamchatSeats opens take nothing today; a take through them would still have to say
// its notices on the diagnostic stream, and a taker with no stream panics on the first one.
func TestTheSeatLookupsTakerSaysItsNoticesOnTheDiagnosticStream(t *testing.T) {
	var diagnostics bytes.Buffer
	verbs := teamchatVerbs(func(string) string { return "" }, &diagnostics)
	taker, ok := verbs.Taker(seat.Config{}).(teamchatlaunch.StoreTaker)
	if !ok {
		t.Fatal("the taker is not the seat store's")
	}
	if taker.Notices != &diagnostics {
		t.Fatal("the taker's notices do not go to the diagnostic stream")
	}
}
