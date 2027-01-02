package teams

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/config"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/host"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/system"
)

// The wired end of an agent-bus session judges a take from when the session joined its seats: a
// record written since then is left, though the session's own record of its conversation is later.
func TestTheWiredEndOfAnAgentBusSessionLeavesATakeMadeSinceItJoined(t *testing.T) {
	const (
		session = "ccy-proj"
		mine    = "11111111-1111-4111-8111-111111111111"
		theirs  = "22222222-2222-4222-8222-222222222222"
		joined  = 1793000000000
	)
	home, runtimeDir, checkout := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(membership.Desired{
		V: 1, Session: session, Kind: membership.KindCcy, Checkout: checkout, Generation: 1, WrittenMS: joined,
		Seats: []membership.Seat{{Team: "alpha", Seat: "1"}}, Farewell: []membership.Farewell{},
	})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(membership.Dir(runtimeDir, session), membership.File), string(data))
	if err := os.Mkdir(filepath.Join(checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(checkout, ".claude/ccy/pingbus/sessions", session)
	write(filepath.Join(own, "applied.json"),
		`{"v":1,"generation":1,"seats":[{"team":"alpha","seat":"1","handle":"proj.1+local.podman","state":"held"}],"refused":[]}`)
	write(filepath.Join(own, conversation.File),
		`{"v":1,"session":"`+session+`","session_id":"`+mine+`","source":"startup","written_ms":1793000000002}`)
	for _, id := range []string{mine, theirs} {
		write(filepath.Join(checkout, ".claude/ccy/projects/-workspace", id+".jsonl"), "{}\n")
	}
	if err := conversation.RecordSeatsOf(membership.KindCcy, checkout, "1@alpha", theirs, conversation.SourceFresh, joined+1); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{"HOME": home, "XDG_RUNTIME_DIR": runtimeDir}
	h := host.New(config.Config{})
	h.Getenv = func(k string) string { return env[k] }
	got, err := newLaunch(h, nil, &system.Cmd{}).SyncSeats(membership.KindCcy, checkout, session)
	if err != nil || got.Nothing == "" {
		t.Fatalf("SyncSeats = %+v, %v; want nothing carried", got, err)
	}
	seated, err := conversation.ForSeatsOf(membership.KindCcy, checkout, "1@alpha", conversation.Here(h.Getenv))
	if err != nil || seated.ID != theirs {
		t.Fatalf("ForSeats = %+v, %v; the later take was overwritten", seated, err)
	}
}
