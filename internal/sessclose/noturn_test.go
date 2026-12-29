package sessclose

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation/convtest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

// lookedUpSession is a world holding one session whose conversation is recorded and whose
// transcript is found through the real lookup.
type lookedUpSession struct {
	*world
	name, checkout, sid string
	// path is where its transcript is: none is there until the session's first turn.
	path string
}

// lookedUp makes a session of the launcher prefix. A transcript found is read as the world's own.
func lookedUp(t *testing.T, prefix string) lookedUpSession {
	t.Helper()
	home, checkout := t.TempDir(), t.TempDir()
	getenv := homeAt(home)
	const sid = "11111111-2222-4333-8444-555555555555"
	s := lookedUpSession{name: prefix + "-proj", checkout: checkout, sid: sid}
	s.world = newWorld(t, s.name)
	rec := registry.Record{
		Name: s.name, Dir: checkout, Launcher: "/x/" + prefix, Prefix: prefix,
		Restore: true, Args: []string{"--teams", "1@beta"},
	}
	if err := s.store.Write(rec); err != nil {
		t.Fatal(err)
	}
	// cc records its conversation in the git checkout it runs in.
	if err := os.Mkdir(filepath.Join(checkout, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	convtest.TeamchatSession(t, rec, getenv, s.sid)
	s.path = s.transcriptIn(t, prefix, conversation.ClaudeHome(getenv))
	lookUp := New(s.c.Tmux, s.c.Registry, getenv).Transcript
	s.c.Transcript = func(rec registry.Record) (string, error) {
		if _, err := lookUp(rec); err != nil {
			return "", err
		}
		return "/t/" + rec.Name + ".jsonl", nil
	}
	return s
}

func homeAt(home string) func(string) string {
	return func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
}

// transcriptIn is the transcript's path with Claude's configuration at claudeHome, its directory
// made.
func (s lookedUpSession) transcriptIn(t *testing.T, prefix, claudeHome string) string {
	t.Helper()
	dir, err := transcript.Dir(prefix, s.checkout, claudeHome)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, s.sid+".jsonl")
}

// written writes the transcript at path, as a first turn does.
func written(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// thereButUnreadable is each way something is at the transcript's path and cannot be read as one.
var thereButUnreadable = map[string]func(path string) error{
	"a link to itself": func(path string) error { return os.Symlink(path, path) },
	"a link to nothing": func(path string) error {
		return os.Symlink(path+".gone", path)
	},
	"a directory": func(path string) error { return os.Mkdir(path, 0o700) },
}

// closedWithoutACompaction holds r to the close of a session with no turn.
func (s lookedUpSession) closedWithoutACompaction(t *testing.T, r Result) {
	t.Helper()
	typed := s.typedInto(s.name)
	exitAlone := slices.Equal(typed, []string{"/exit"})
	if r.Outcome != Exited || r.Compacted || !exitAlone || s.killed(s.name) {
		t.Fatalf("result %+v typed %q", r, typed)
	}
	if r.Note != "record kept; not compacted: it has no transcript, so it has had no turn" {
		t.Fatalf("note %q", r.Note)
	}
}

// C3a: a session that has had no turn has nothing to compact: it is sent /exit alone, and the
// note says why.
func TestASessionWithNoTurnIsClosedWithoutACompaction(t *testing.T) {
	s := lookedUp(t, "ccy")
	s.closedWithoutACompaction(t, one(t, s.close(Target{Name: s.name})))
}

// The named limit of C3a: a transcript that is not there reads as no turn, also one that was
// written and has gone since.
func TestATranscriptGoneSinceItsTurnsReadsAsNoTurn(t *testing.T) {
	s := lookedUp(t, "ccy")
	written(t, s.path)
	if err := os.Remove(s.path); err != nil {
		t.Fatal(err)
	}
	s.closedWithoutACompaction(t, one(t, s.close(Target{Name: s.name})))
}

// The named limit of C3a for cc, whose transcripts are under Claude's configuration directory:
// one written under another such directory than the close looks in reads as no turn.
func TestATranscriptUnderAnotherClaudeHomeReadsAsNoTurn(t *testing.T) {
	s := lookedUp(t, "cc")
	written(t, s.transcriptIn(t, "cc", t.TempDir()))
	s.closedWithoutACompaction(t, one(t, s.close(Target{Name: s.name})))
}

// Pin, passes before and after C3a: the same session with its transcript written is compacted
// first.
func TestTheSameSessionWithATranscriptIsStillCompacted(t *testing.T) {
	for _, prefix := range []string{"ccy", "cc"} {
		s := lookedUp(t, prefix)
		written(t, s.path)
		r := one(t, s.close(Target{Name: s.name}))
		typed := s.typedInto(s.name)
		if r.Outcome != Exited || !r.Compacted || !slices.Equal(typed, []string{CompactText, "/exit"}) {
			t.Fatalf("%s: result %+v typed %q", prefix, r, typed)
		}
	}
}

// The strict twin of C3a: something at the transcript's path that cannot be read is not a
// session with no turn. The close fails with nothing typed, the session left running.
func TestATranscriptThereButUnreadableIsNotNoTurn(t *testing.T) {
	for how, make := range thereButUnreadable {
		s := lookedUp(t, "ccy")
		if err := make(s.path); err != nil {
			t.Fatal(err)
		}
		r := one(t, s.close(Target{Name: s.name}))
		if r.Outcome != Failed || len(s.typedInto(s.name)) != 0 || s.killed(s.name) {
			t.Fatalf("%s: result %+v typed %q", how, r, s.typedInto(s.name))
		}
		if !strings.HasPrefix(r.Note, "its transcript could not be found: ") {
			t.Fatalf("%s: note %q", how, r.Note)
		}
	}
}

// W4: a wind-down skips a session that has had no turn, typing nothing.
func TestCompactSkipsASessionWithNoTurn(t *testing.T) {
	s := lookedUp(t, "ccy")
	r := s.c.Compact(t.Context(), s.name, s.now.Add(DefaultWaits.Compact))
	if r.Outcome != Skipped || len(s.typedInto(s.name)) != 0 {
		t.Fatalf("result %+v typed %q", r, s.typedInto(s.name))
	}
	if r.Note != "not compacted: it has no transcript, so it has had no turn" {
		t.Fatalf("note %q", r.Note)
	}
}

// W4's strict twin: a wind-down fails, not skips, a session whose transcript cannot be read.
func TestCompactDoesNotSkipATranscriptThereButUnreadable(t *testing.T) {
	for how, make := range thereButUnreadable {
		s := lookedUp(t, "ccy")
		if err := make(s.path); err != nil {
			t.Fatal(err)
		}
		r := s.c.Compact(t.Context(), s.name, s.now.Add(DefaultWaits.Compact))
		if r.Outcome != Failed || len(s.typedInto(s.name)) != 0 {
			t.Fatalf("%s: result %+v typed %q", how, r, s.typedInto(s.name))
		}
	}
}
