package tokenfailover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
)

// asDirectory makes path a directory holding a file, so reading it as a file or removing it as a
// file fails the same way for any user.
func asDirectory(t *testing.T, path string) {
	t.Helper()
	writeFile(t, filepath.Join(path, "inside"), "x\n")
}

// wantErrorAbout fails unless err is set and its text names what went wrong.
func wantErrorAbout(t *testing.T, err error, what string, words ...string) {
	t.Helper()

	if err == nil {
		t.Fatalf("%s: no error", what)
	}

	for _, word := range words {
		if !strings.Contains(err.Error(), word) {
			t.Fatalf("%s: error %q does not mention %q", what, err, word)
		}
	}
}

// A state file that cannot be read or removed is an error that names it, never an empty answer: a
// failover that read nothing would act as though nothing were recorded.
func TestAStateFileThatCannotBeReadOrRemovedIsAnError(t *testing.T) {
	s := state{dir: t.TempDir()}

	asDirectory(t, s.path("waiting", "ccy-a"))

	_, _, err := s.waiting("ccy-a")
	wantErrorAbout(t, err, "reading a directory as a waiting record", "read", "waiting")

	wantErrorAbout(t, s.remove(s.path("waiting", "ccy-a")), "removing a directory that holds a file", "remove")
	wantErrorAbout(t, s.clearWaiting("ccy-a"), "clearing a waiting record that cannot be removed", "remove")
}

// A record that is not what the failover wrote is an error that names the file.
func TestAStateFileOfTheWrongShapeIsAnError(t *testing.T) {
	s := state{dir: t.TempDir()}

	writeFile(t, s.path("exhausted", "alpha"), "soon\n")
	writeFile(t, s.path("waiting", "ccy-a"), "soon\n")
	writeFile(t, s.path("cooldown", "ccy-a"), "1 2 three\n")

	_, _, err := s.exhaustedUntil("alpha", now)
	wantErrorAbout(t, err, "an exhausted record", "not one epoch line", "alpha")

	_, _, err = s.waiting("ccy-a")
	wantErrorAbout(t, err, "a waiting record", "not one epoch line", "ccy-a")

	_, _, err = s.cooldown("ccy-a")
	wantErrorAbout(t, err, "a cooldown record", "created", "ccy-a")

	// With no reset given the hold keeps a later time already noted, so the old record is read.
	wantErrorAbout(t, s.noteExhausted("alpha", 0, now), "noting a token whose record cannot be read", "alpha")
}

// A directory the state cannot be made in, or a lock that cannot be opened, stops the run before it
// changes anything.
func TestAStateThatCannotBeMadeOrLockedIsAnError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "in-the-way"), "x\n")

	wantErrorAbout(t, state{dir: filepath.Join(dir, "in-the-way", "state")}.ensure(), "a state under a file", "cannot make")

	s := state{dir: filepath.Join(dir, "state")}
	if err := s.ensure(); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(s.path("lock"), 0o700); err != nil {
		t.Fatal(err)
	}

	_, err := s.lock()
	wantErrorAbout(t, err, "a lock that is a directory", "lock")
}

// A record of a session kept for want of a compaction that cannot be read, or is not what the
// failover wrote, is an error: the daily check must not take it for a clean host.
func TestTheUncompactedRecordsThatCannotBeReadAreErrors(t *testing.T) {
	s := state{dir: t.TempDir()}

	asDirectory(t, s.uncompactedPath("ccy-a"))
	wantErrorAbout(t, s.setUncompacted("ccy-a", "alpha", "why", now), "recording over a directory", "read")
	wantErrorAbout(t, s.clearUncompacted("ccy-a"), "clearing a record that cannot be removed", "remove")

	registry := filepath.Join(t.TempDir(), "sessions")
	listed := state{dir: filepath.Join(filepath.Dir(registry), "token-failover")}
	asDirectory(t, listed.uncompactedPath("ccy-b"))

	_, err := Uncompacted(registry)
	wantErrorAbout(t, err, "listing with a record that is a directory", "uncompacted")

	other := t.TempDir()
	writeFile(t, filepath.Join(other, "token-failover", "uncompacted"), "a file where the folder should be\n")

	_, err = Uncompacted(filepath.Join(other, "sessions"))
	wantErrorAbout(t, err, "listing where the folder is a file", "uncompacted")

	again := state{dir: t.TempDir()}
	writeFile(t, again.uncompactedPath("ccy-a"), "not-an-epoch alpha why\n")
	wantErrorAbout(t, again.setUncompacted("ccy-a", "alpha", "why", now), "recording over a record that is not an epoch", "ccy-a")

	one, err := parseUncompacted("ccy-a", "1796731200 alpha")
	if err != nil || one.Reason != "" || one.Since != now {
		t.Fatalf("a record with no reason: %+v, %v", one, err)
	}

	_, err = parseUncompacted("ccy-a", "1796731200")
	wantErrorAbout(t, err, "a record with no token", "ccy-a")
}

// A session that could not be compacted whose record cannot be written is a failed run, never a
// quiet NOT-COMPACTED the daily check would not hear of.
func TestARecordOfAnUncompactedSessionThatCannotBeWrittenFailsTheRun(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "refused"}}
	asDirectory(t, r.stateDir().path("uncompacted", "ccy-a"))

	res := r.run()
	if res.code != exitFailed || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	requireUntouched(t, r)
}

// A compacted session whose old record cannot be cleared is not moved on a record that would keep
// naming it.
func TestARecordThatCannotBeClearedAfterACompactionFailsTheRun(t *testing.T) {
	r := limitedRig(t)
	asDirectory(t, r.stateDir().path("uncompacted", "ccy-a"))

	res := r.run()
	if res.code != exitFailed || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	requireUntouched(t, r)
}

// A token whose windows both read null has no figure to judge: it is unread, never fine.
func TestATokenWithNoFigureInEitherWindowIsUnread(t *testing.T) {
	entry := map[string]any{"status": "ok", "five_hour_pct": nil, "seven_day_pct": nil}

	got := judge("alpha", entry, 70, now)
	if got.Verdict != VerdictUnread || !strings.Contains(got.Detail, "no window has a figure") {
		t.Fatalf("got %+v", got)
	}
}

func TestNoteOrFallsBackOnlyWhenTheCompactorGaveNothing(t *testing.T) {
	if got := noteOr("", "it was busy"); got != "it was busy" {
		t.Fatalf("no note: %q", got)
	}

	if got := noteOr("a reason", "it was busy"); got != "a reason" {
		t.Fatalf("a note: %q", got)
	}
}
