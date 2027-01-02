package picker

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/flow"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue 363: a session that holds only the dead pane of a failed start is listed by ccy's tmux
// and has no agent, so the picker treats it as not running wherever it would act on the agent.

// holdOnly makes name the one session of ccy's tmux, listed as over.
func (h rig) holdOnly(name string) {
	h.On("tmux -L ccy list-sessions", ":"+name+":0:"+h.Checkout()+"\n", 0)
}

func TestASeatWhoseSessionHoldsOnlyAFailedStartTakesARunningSession(t *testing.T) {
	h := newRig(t)
	h.holdOnly("ccy-proj")
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, "1"))
	if slices.Contains(labels, addThisSession) {
		t.Fatalf("a failed start has no session to add to a team: %q", labels)
	}
	if !slices.ContainsFunc(labels, func(l string) bool { return strings.HasPrefix(l, addToSeat) }) {
		t.Fatalf("the seat's session does not run, so its seat can take one: %q", labels)
	}
	// It is still attached, to read why the start failed.
	if !slices.Contains(labels, "Attach this terminal to the seat's session") {
		t.Fatalf("a held session stays attachable: %q", labels)
	}
}

func TestASeatOnlyAHeldSessionNamesDoesNotStopTheStartOffer(t *testing.T) {
	h := newRig(t)
	h.inProject()
	h.On("git remote get-url origin", "git@github.com:example-org/proj.git\n", 0)
	h.WriteHostVars(t, hostVarsUndescribed)
	h.Script.Gum = []string{"YES"}
	h.holdOnly("ccy-proj")
	s, err := h.b.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r := &run{p: h.p, snap: s}
	err = r.offerJoinHere(t.Context())
	if code, ok := flow.ExitCodeOf(err); !ok || code != term.ExitOK {
		t.Fatalf("no agent holds a seat here, so a session is offered: %v, asked %q", err, h.Script.GumLog)
	}
}

// oldAndZed is a held ccy-old and a stopped ccy-zed, whose record the seat shows, both naming
// seat dev; ccy-old's restore is on, ccy-zed's as given.
func (h rig) oldAndZed(t *testing.T, zedRestore string) {
	t.Helper()
	h.holdOnly("ccy-old")
	teamtest.MustWrite(t, filepath.Join(h.Root, "home/.local/state/ccy/sessions/ccy-zed"),
		"ccy-session-record 1\nname=ccy-zed\ndir="+h.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore="+zedRestore+"\narg=--teams\narg=dev@alpha\n")
}

func (h rig) restores(t *testing.T, name string) bool {
	t.Helper()
	store, err := h.p.Seats.Registry()
	if err != nil {
		t.Fatal(err)
	}
	rec, err := store.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Restore
}

// A record the seat does not show restores into it all the same, so the takeover turns it off:
// left on, `session add` refuses the seat.
func TestATakeoverTurnsOffARestoringRecordTheSeatDoesNotShow(t *testing.T) {
	h := newRig(t)
	h.oldAndZed(t, "no")
	h.takeOver(t, "|ccy-other", "|worker", "|YES")
	h.wantRuns(t, []string{"add", "ccy-other", "alpha/dev", "--role=worker"})
	if h.restores(t, "ccy-old") {
		t.Fatal("ccy-old still restarts into the seat")
	}
}

func TestATakeoverTurnsOffEveryRestoringRecordOfTheSeat(t *testing.T) {
	h := newRig(t)
	h.oldAndZed(t, "yes")
	h.takeOver(t, "|ccy-other", "|worker", "|YES")
	if h.restores(t, "ccy-old") || h.restores(t, "ccy-zed") {
		t.Fatal("a record still restarts into the seat")
	}
	if said := teamtest.Flat(h.HeaderOf(2)); !strings.Contains(said, "ccy-old and ccy-zed are set to restart into this seat after a reboot; attaching ccy-other stops that") {
		t.Fatalf("header %q", said)
	}
}

func TestATakeoverOfTwoRecordsWhoseAddFailsPutsBothRestoresBack(t *testing.T) {
	h := newRig(t)
	h.oldAndZed(t, "yes")
	h.ses.code = term.ExitFailure
	h.takeOver(t, "|ccy-other", "|worker", "|YES")
	if !h.restores(t, "ccy-old") || !h.restores(t, "ccy-zed") {
		t.Fatal("the failed add left a restore off")
	}
	h.wantErr(t, "Sessions ccy-old and ccy-zed will not be started again after a reboot.")
}

// The second record is gone by the time its restore is turned off: nothing is added, and the
// first is on again.
func TestATakeoverThatCannotTurnOffEveryRestoreLeavesThemAsTheyWere(t *testing.T) {
	h := newRig(t)
	h.oldAndZed(t, "yes")
	h.devRecord(t, "yes")
	h.ses.list = []hot.Session{h.other()}
	h.Script.Fzf = []string{"|ccy-other", "|worker", "|YES"}
	r := h.run1(t)
	store, err := h.p.Seats.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveSession("ccy-zed"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.do(t.Context(), actAddToSeat, h.row(t, r.snap, "dev")); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t)
	if !h.restores(t, "ccy-old") {
		t.Fatal("ccy-old was left with its restore off")
	}
}

func TestAHeldSessionWhoseRecordRestoresItsSeatIsTakenOver(t *testing.T) {
	h := newRig(t)
	h.devRecord(t, "yes")
	h.holdOnly("ccy-old")
	r := h.run1(t)
	if got := r.restoredBy(h.row(t, r.snap, "dev")); !slices.Equal(got, []string{"ccy-old"}) {
		t.Fatalf("the record still starts ccy-old into the seat, got %q", got)
	}
}
