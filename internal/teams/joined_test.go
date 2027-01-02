package teams

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
)

// An agent-bus session joined its seats when its launch wrote its membership; a session with none,
// or no runtime directory, has no such time, and a membership that cannot be read is an error.
func TestAgentBusJoinedIsWhenTheMembershipWasWritten(t *testing.T) {
	runtimeDir := t.TempDir()
	data, err := json.Marshal(membership.Desired{
		V: 1, Session: "ccy-proj", Kind: membership.KindCcy, Checkout: "/srv/proj", Generation: 1, WrittenMS: 7,
		Seats: []membership.Seat{{Team: "alpha", Seat: "1"}}, Farewell: []membership.Farewell{},
	})
	if err != nil {
		t.Fatal(err)
	}
	for session, content := range map[string]string{"ccy-proj": string(data), "ccy-bad": "cut sho"} {
		dir := membership.Dir(runtimeDir, session)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, membership.File), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, session, runtime string
		want                   int64
		found, fails           bool
	}{
		{"its membership", "ccy-proj", runtimeDir, 7, true, false},
		{"no membership", "ccy-none", runtimeDir, 0, false, false},
		{"no runtime directory", "ccy-proj", "", 0, false, false},
		{"unreadable", "ccy-bad", runtimeDir, 0, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			joined := agentBusJoined(func(string) string { return c.runtime })
			got, found, err := joined(registry.Record{Name: c.session, Prefix: membership.KindCcy, Args: []string{"--teams", "1@alpha"}})
			if got != c.want || found != c.found || (err != nil) != c.fails {
				t.Fatalf("joined = %d, %v, %v; want %d, %v, error %v", got, found, err, c.want, c.found, c.fails)
			}
		})
	}
}
