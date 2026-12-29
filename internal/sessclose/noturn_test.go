package sessclose

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation/convtest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

// lookedUp gives the world's ccy-proj a recorded conversation and finds its transcript through
// the real lookup. written says whether that transcript is there: none is until the session's
// first turn. A transcript found is read as the world's own.
func lookedUp(t *testing.T, written bool) *world {
	t.Helper()
	home, checkout := t.TempDir(), t.TempDir()
	getenv := func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
	const sid = "11111111-2222-4333-8444-555555555555"
	w := newWorld(t, "ccy-proj")
	rec := registry.Record{Name: "ccy-proj", Dir: checkout, Launcher: "/x/ccy", Prefix: "ccy", Restore: true, Args: []string{"--teams", "1@beta"}}
	if err := w.store.Write(rec); err != nil {
		t.Fatal(err)
	}
	convtest.TeamchatSession(t, rec, getenv, sid)
	if written {
		dir, err := transcript.Dir("ccy", checkout, conversation.ClaudeHome(getenv))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sid+".jsonl"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lookUp := New(w.c.Tmux, w.c.Registry, getenv).Transcript
	w.c.Transcript = func(rec registry.Record) (string, error) {
		if _, err := lookUp(rec); err != nil {
			return "", err
		}
		return "/t/" + rec.Name + ".jsonl", nil
	}
	return w
}

// C3a: a session that has had no turn has nothing to compact: it is sent /exit alone, and the
// note says why.
func TestASessionWithNoTurnIsClosedWithoutACompaction(t *testing.T) {
	w := lookedUp(t, false)
	r := one(t, w.close(Target{Name: "ccy-proj"}))
	if r.Outcome != Exited || r.Compacted || !slices.Equal(w.typedInto("ccy-proj"), []string{"/exit"}) || w.killed("ccy-proj") {
		t.Fatalf("result %+v typed %q", r, w.typedInto("ccy-proj"))
	}
	if r.Note != "record kept; not compacted: it has no transcript, so it has had no turn" {
		t.Fatalf("note %q", r.Note)
	}
}

// The strict twin of C3a: the same session with its transcript written is compacted first.
func TestTheSameSessionWithATranscriptIsStillCompacted(t *testing.T) {
	w := lookedUp(t, true)
	r := one(t, w.close(Target{Name: "ccy-proj"}))
	if r.Outcome != Exited || !r.Compacted || !slices.Equal(w.typedInto("ccy-proj"), []string{CompactText, "/exit"}) {
		t.Fatalf("result %+v typed %q", r, w.typedInto("ccy-proj"))
	}
}

// W4: a wind-down skips a session that has had no turn, typing nothing.
func TestCompactSkipsASessionWithNoTurn(t *testing.T) {
	w := lookedUp(t, false)
	r := w.c.Compact(t.Context(), "ccy-proj", w.now.Add(DefaultWaits.Compact))
	if r.Outcome != Skipped || len(w.typedInto("ccy-proj")) != 0 {
		t.Fatalf("result %+v typed %q", r, w.typedInto("ccy-proj"))
	}
	if r.Note != "not compacted: it has no transcript, so it has had no turn" {
		t.Fatalf("note %q", r.Note)
	}
}
