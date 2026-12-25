package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
)

// A named session the restore left undone was asked for and is not set going.
func TestSetGoingWithANameThatWasNeverSetGoingFails(t *testing.T) {
	for _, going := range []restore.Going{restore.GoingNotStarted, restore.GoingUntouched} {
		h := goingHost(t)
		e := pending("ccy-b", "ccy", realDir(t, h, "b"))
		e.Going, e.Detail = going, "why"
		writeEntries(t, h, e)

		exitCodeIs(t, h.run("set-going", "ccy-b"), 1, h)
		contains(t, "report", h.stderr(), "ccy-b: not waiting to be set going", "None of the named sessions is waiting to be set going.")
	}
}

// The line a named run ends on speaks of its names, not of the whole restore.
func TestSetGoingWithOnlyFinishedNamesSaysSoOfThoseNames(t *testing.T) {
	h := goingHost(t)
	e := pending("ccy-b", "ccy", realDir(t, h, "b"))
	e.Going = restore.GoingNone
	writeEntries(t, h, e)

	exitCodeIs(t, h.run("set-going", "ccy-b", "ccy-b"), 0, h)
	contains(t, "report", h.stderr(), "None of the named sessions is waiting to be set going.")
}

// A name given twice beside a finished one is typed into once.
func TestSetGoingWithARepeatedAndAFinishedName(t *testing.T) {
	h := goingHost(t)
	a := realDir(t, h, "a")
	writeTranscript(t, ccyTranscript(a), 5000)
	done := pending("ccy-b", "ccy", realDir(t, h, "b"))
	done.Going = restore.GoingNone
	writeEntries(t, h, pending("ccy-a", "ccy", a), done)
	h.sessions("ccy-a 0 " + a)
	showScreen(h, "ccy-a", promptScreen)

	exitCodeIs(t, h.run("set-going", "ccy-a", "ccy-a", "ccy-b"), 0, h)

	if got := typedInto(h, "ccy-a"); got != "-l continue|Enter" {
		t.Fatalf("typed %q", got)
	}
}

// Without a manifest the command the hint names would be refused.
func TestARestoreWithNoManifestWrittenNamesNoSetGoingCommand(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	a := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})

	if err := os.MkdirAll(filepath.Join(h.env["CCY_STATE_DIR"], "last-restore", "in-the-way"), 0o700); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("restore"), 1, h)

	if said := h.stderr(); strings.Contains(said, "sessions set-going") {
		t.Fatalf("a command that would be refused is named: %q", said)
	}
}

func TestARestoreThatStartsNothingNamesNoSetGoingCommand(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	exitCodeIs(t, h.run("restore"), 0, h)

	if said := h.stderr(); strings.Contains(said, "sessions set-going") {
		t.Fatalf("a command with no session is named: %q", said)
	}
}
