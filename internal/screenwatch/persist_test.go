package screenwatch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memState struct {
	state   State
	have    bool
	saves   int
	failing error
}

func (m *memState) Load() (State, bool, error) { return m.state, m.have, nil }

func (m *memState) Save(s State) error {
	if m.failing != nil {
		return m.failing
	}
	m.state, m.have = s, true
	m.saves++
	return nil
}

func TestARestoredMachineDoesNotRaiseAnEpisodeAgain(t *testing.T) {
	m := NewMachine(testConfig())
	var raised []Event
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		raised = append(raised, m.Observe(abnormal("seat-a", at(d)))...)
	}
	if len(raised) != 1 {
		t.Fatalf("raised %+v", raised)
	}
	back := NewMachine(testConfig())
	back.Restore(m.Snapshot())
	if ev := back.Observe(abnormal("seat-a", at(80*time.Second))); len(ev) != 0 {
		t.Fatalf("a restart raised the episode again: %+v", ev)
	}
	if ev := back.Observe(abnormal("seat-a", at(60*time.Second+15*time.Minute))); len(ev) != 1 || ev[0].Kind != Remind {
		t.Fatalf("the reminder due after the restart: %+v", ev)
	}
}

func TestARestoredMachineKeepsATypedHoldThatBeganBeforeTheRestart(t *testing.T) {
	m := NewMachine(testConfig())
	m.Observe(typed("seat-a", at(0), "half a thought"))
	back := NewMachine(testConfig())
	back.Restore(m.Snapshot())
	ev := back.Observe(typed("seat-a", at(15*time.Minute), "half a thought"))
	if len(ev) != 1 || ev[0].Kind != Raise || ev[0].Cause != CauseStalled || ev[0].Since != t0 {
		t.Fatalf("a restart forgot the typed hold: %+v", ev)
	}
}

func TestARestoredRouterKeepsItsCeilingAndWhatWasAnnounced(t *testing.T) {
	r := NewRouter(routeConfig())
	for i := range 6 {
		r.Route(at(time.Duration(i)*6*time.Minute), "coord", raiseOf(fmt.Sprintf("seat-%d", i)), Version{})
	}
	back := NewRouter(routeConfig())
	back.Restore(r.Snapshot())
	got := back.Route(at(37*time.Minute), "coord", raiseOf("seat-9"), Version{})
	if count(got, MsgRaise) != 0 || count(got, MsgDigest) != 1 {
		t.Fatalf("after a restart the ceiling was reset: %+v", got)
	}
	cleared := back.Route(at(38*time.Minute), "coord", Event{Kind: Clear, Seat: "seat-0", Cause: CauseAbnormal, Since: t0}, Version{})
	if len(cleared) != 1 || cleared[0].Kind != MsgClear {
		t.Fatalf("a seat told of before the restart gets its clear after it: %+v", cleared)
	}
}

func TestAStateFileIsWrittenWholeAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	store := FileState{Path: path}
	if _, found, err := store.Load(); err != nil || found {
		t.Fatalf("a first run has no state: found %v, err %v", found, err)
	}
	want := State{Episodes: map[string]EpisodeState{"seat-a": {Raised: true, Cause: CauseAbnormal, Since: t0, Reminders: 2}}}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.Load()
	if err != nil || !found || !got.Episodes["seat-a"].Raised || got.Episodes["seat-a"].Reminders != 2 || !got.Episodes["seat-a"].Since.Equal(t0) {
		t.Fatalf("got %+v, found %v, err %v", got, found, err)
	}
}

func TestAStateFileOfAnotherVersionIsRefusedNotLoadedAsZeroValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"V":7,"Episodes":{"seat-a":{"Raised":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, found, err := (FileState{Path: path}).Load()
	if err == nil || found || !strings.Contains(err.Error(), "version 7") {
		t.Fatalf("found %v, err %v: a layout this does not read must be said, not taken as an empty state", found, err)
	}
	if !errors.Is(err, ErrStateUnusable) {
		t.Fatalf("err %v: another layout is unusable, which trying again will not change", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (FileState{Path: bad}).Load(); !errors.Is(err, ErrStateUnusable) {
		t.Fatalf("err %v: a state that is not JSON is unusable", err)
	}
	if _, _, err := (FileState{Path: t.TempDir()}).Load(); err == nil || errors.Is(err, ErrStateUnusable) {
		t.Fatalf("err %v: a read that failed is not an unusable state, it may pass on a retry", err)
	}
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"Episodes":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (FileState{Path: old}).Load(); err == nil {
		t.Fatal("a state with no version loaded")
	}
}

func TestAStateFileThatCannotBeReadIsAnErrorNotAFreshStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (FileState{Path: path}).Load(); err == nil {
		t.Fatal("a corrupt state file read as a fresh start, which would raise everything again")
	}
}

func TestALoopResumedFromItsStateDoesNotRaiseAgainAndKeepsWhatItCouldNotSend(t *testing.T) {
	store := &memState{}
	bus, stamp := &fakeBus{}, &fakeStamp{}
	panes := map[string]string{"seat-a": dialogPane}
	build := func() *Loop {
		l := newLoop(t, fakeScreens{panes: panes}, bus, stamp)
		l.deps.State = store
		if err := l.Resume(); err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := build()
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	if len(bus.notices) != 1 || store.saves == 0 {
		t.Fatalf("%d notices, %d saves", len(bus.notices), store.saves)
	}
	l = build()
	if err := l.Step(context.Background(), at(80*time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 1 {
		t.Fatalf("a restarted detector sent %d notices, want the one already sent", len(bus.notices))
	}
}

func TestASeatMissingFromOneRegistryReadIsNotForgotten(t *testing.T) {
	panes := map[string]string{"seat-a": dialogPane}
	bus := &fakeBus{}
	seats := &mutableSeats{seats: []Seat{{Name: "seat-a", Team: "team-a", ID: "id-a", StartedAt: t0.Add(-time.Hour)}}}
	l := NewLoop(Deps{Seats: seats, Screens: fakeScreens{panes: panes}, Bus: bus, Version: fakeVersion{}, Stamp: &fakeStamp{}, State: &memState{}}, testConfig(), routeConfig())
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	listed := seats.seats
	seats.seats = nil
	if err := l.Step(context.Background(), at(80*time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 1 {
		t.Fatalf("one short registry read sent %+v", bus.notices)
	}
	seats.seats = listed
	if err := l.Step(context.Background(), at(100*time.Second)); err != nil {
		t.Fatal(err)
	}
	seats.seats = nil
	for d := 120 * time.Second; d <= 140*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	if len(bus.notices) != 2 || bus.notices[1].Kind != NoticeCleared || !hasLine(bus.notices[1], "now: ended") {
		t.Fatalf("two absent reads in a row: %+v, want the seat cleared as ended", bus.notices)
	}
}

type mutableSeats struct{ seats []Seat }

func (m *mutableSeats) Seats(context.Context) ([]Seat, error) { return m.seats, nil }

func TestStateIsNotSavedWhileAMessageIsStillQueued(t *testing.T) {
	store := &memState{}
	bus, stamp := &fakeBus{}, &fakeStamp{}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": dialogPane}}, bus, stamp)
	l.deps.State = store
	for d := time.Duration(0); d < 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	saved := store.saves
	bus.failWith = fmt.Errorf("bus down")
	if err := l.Step(context.Background(), at(60*time.Second)); err == nil {
		t.Fatal("the failed send was not an error")
	}
	if store.saves != saved {
		t.Fatalf("state saved with a raise unsent: a restart would take it as told")
	}
}

func TestAStateThatCannotBeSavedIsAnErrorOfTheStep(t *testing.T) {
	store := &memState{failing: fmt.Errorf("disk full")}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": box("● done")}}, &fakeBus{}, &fakeStamp{})
	l.deps.State = store
	if err := l.Step(context.Background(), at(0)); err == nil {
		t.Fatal("a state that was not kept was not an error")
	}
}
