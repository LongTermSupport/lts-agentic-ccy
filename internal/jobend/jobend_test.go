package jobend

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// seat is a fake job seat: a pane whose looks are scripted, and the lines typed into it. A look
// is the next one after each poll; the last repeats. Typing a line may change what is scripted.
type seat struct {
	t       *testing.T
	looks   []Look
	typed   []string
	onType  map[string]func(s *seat)
	gone    bool
	lookErr error
	typeErr error
	goneErr error
	// typeErrFor makes typing one line fail, whatever else is typed.
	typeErrFor map[string]error
	now        time.Time
}

func (s *seat) Look(context.Context) (Look, error) {
	if s.lookErr != nil {
		return Look{}, s.lookErr
	}
	l := s.looks[0]
	if len(s.looks) > 1 {
		s.looks = s.looks[1:]
	}
	return l, nil
}

func (s *seat) Type(_ context.Context, line string) error {
	if s.typeErr != nil {
		return s.typeErr
	}
	if err := s.typeErrFor[line]; err != nil {
		return err
	}
	s.typed = append(s.typed, line)
	if f := s.onType[line]; f != nil {
		f(s)
	}
	return nil
}

func (s *seat) Gone(context.Context) (bool, error) { return s.gone, s.goneErr }

// engine is a fake container engine: whether the container exists, and what was removed.
type engine struct {
	exists    bool
	stays     bool // a removal does not take
	existsErr error
	removeErr error
	// afterRemoveErr is what asking whether the container exists says once it has been removed.
	afterRemoveErr error
	removed        []string
}

func (e *engine) Exists(context.Context, string) (bool, error) {
	if len(e.removed) > 0 && e.afterRemoveErr != nil {
		return false, e.afterRemoveErr
	}
	return e.exists, e.existsErr
}

func (e *engine) Remove(_ context.Context, name string) error {
	e.removed = append(e.removed, name)
	if e.removeErr == nil && !e.stays {
		e.exists = false
	}
	return e.removeErr
}

var (
	ready  = func(text string) Look { return Look{State: screen.Ready, Text: text} }
	busy   = func(text string) Look { return Look{State: screen.Busy, Text: text} }
	typedL = func(text string) Look { return Look{State: screen.Typed, Text: text} }
)

// rig is an Ender over a fake seat and engine with a fake clock that Sleep advances.
type rig struct {
	seat *seat
	eng  *engine
	end  *Ender
}

func newRig(t *testing.T, looks ...Look) *rig {
	t.Helper()
	s := &seat{t: t, looks: looks, now: time.Unix(1_000_000, 0), onType: map[string]func(*seat){}}
	e := &engine{}
	r := &rig{seat: s, eng: e}
	r.end = &Ender{
		Pane: s, Engine: e,
		Now:   func() time.Time { return s.now },
		Sleep: func(d time.Duration) { s.now = s.now.Add(d) },
		Waits: Waits{Ready: time.Minute, Clear: 30 * time.Second, Exit: 30 * time.Second, Poll: time.Second},
	}
	return r
}

// clearTakes makes /clear change the screen to a fresh one, which is what it does.
func (r *rig) clearTakes() {
	r.seat.onType["/clear"] = func(s *seat) { s.looks = []Look{ready("fresh")} }
}

// exitEnds makes /exit end the session.
func (r *rig) exitEnds() {
	r.seat.onType["/exit"] = func(s *seat) { s.gone = true }
}

func TestAnAnsweredSeatIsClearedThenExitedAndLeavesNoContainer(t *testing.T) {
	r := newRig(t, ready("the answer was written"))
	r.clearTakes()
	r.exitEnds()
	res, err := r.end.End(context.Background(), "container-A")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.seat.typed, []string{"/clear", "/exit"}) {
		t.Fatalf("typed %q, want /clear then /exit", r.seat.typed)
	}
	if !res.ScreenChanged || !res.Exited || res.RemovedContainer || len(r.eng.removed) != 0 {
		t.Fatalf("result %+v removed %v", res, r.eng.removed)
	}
}

// /exit is never typed until /clear has taken effect: a screen that does not change leaves the
// seat running, and the end says so.
func TestExitIsNotTypedWhileTheClearHasNotTakenEffect(t *testing.T) {
	r := newRig(t, ready("the answer was written")) // /clear changes nothing
	r.exitEnds()
	_, err := r.end.End(context.Background(), "container-A")
	if err == nil || !strings.Contains(err.Error(), "/clear") {
		t.Fatalf("err %v, want the /clear that did not take effect", err)
	}
	if !slices.Equal(r.seat.typed, []string{"/clear"}) {
		t.Fatalf("typed %q: /exit must wait for the clear", r.seat.typed)
	}
	if r.seat.gone {
		t.Fatal("the seat ended without /exit")
	}
}

// A seat in a turn is never interrupted: the end waits for its box.
func TestABusySeatIsWaitedForNotInterrupted(t *testing.T) {
	r := newRig(t, busy("working"), busy("working"), ready("done"))
	r.clearTakes()
	r.exitEnds()
	if _, err := r.end.End(context.Background(), "container-A"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.seat.typed, []string{"/clear", "/exit"}) {
		t.Fatalf("typed %q", r.seat.typed)
	}
}

// A box that never readies fails the end with nothing typed.
func TestABoxThatNeverReadiesTypesNothing(t *testing.T) {
	r := newRig(t, busy("working"))
	_, err := r.end.End(context.Background(), "container-A")
	if err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatalf("err %v", err)
	}
	if len(r.seat.typed) != 0 {
		t.Fatalf("typed %q", r.seat.typed)
	}
}

// Unsent text in the box is never typed over: the seat is left, and the end fails.
func TestUnsentTextIsNeverTypedOver(t *testing.T) {
	r := newRig(t, typedL("half a line"))
	_, err := r.end.End(context.Background(), "container-A")
	if err == nil || !strings.Contains(err.Error(), "unsent") {
		t.Fatalf("err %v", err)
	}
	if len(r.seat.typed) != 0 {
		t.Fatalf("typed %q", r.seat.typed)
	}
}

// A seat that does not end after /exit is reported, and its container is left to the reaper.
func TestASeatThatDoesNotEndAfterExitIsReported(t *testing.T) {
	r := newRig(t, ready("answer"))
	r.clearTakes() // /exit changes nothing
	r.eng.exists = true
	_, err := r.end.End(context.Background(), "container-A")
	if err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("err %v", err)
	}
	if len(r.eng.removed) != 0 {
		t.Fatalf("removed %q while the seat still runs", r.eng.removed)
	}
}

// A container still there after the seat ended is removed, and the result says so.
func TestAContainerLeftAfterTheSeatEndedIsRemoved(t *testing.T) {
	r := newRig(t, ready("answer"))
	r.clearTakes()
	r.exitEnds()
	r.eng.exists = true
	res, err := r.end.End(context.Background(), "container-A")
	if err != nil {
		t.Fatal(err)
	}
	if !res.RemovedContainer || !slices.Equal(r.eng.removed, []string{"container-A"}) {
		t.Fatalf("result %+v removed %q", res, r.eng.removed)
	}
}

// A container that stays after its removal, or whose removal fails, fails the end: the job's
// guarantee is a container that is gone.
func TestAContainerThatStaysFailsTheEnd(t *testing.T) {
	for name, set := range map[string]func(e *engine){
		"removal does not take": func(e *engine) { e.stays = true },
		"removal fails":         func(e *engine) { e.removeErr = errors.New("busy") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, ready("answer"))
			r.clearTakes()
			r.exitEnds()
			r.eng.exists = true
			set(r.eng)
			if _, err := r.end.End(context.Background(), "container-A"); err == nil || !strings.Contains(err.Error(), "container-A") {
				t.Fatalf("err %v, want the container named", err)
			}
		})
	}
}

// What the pane, the typing or the engine says that cannot be read is a failure, never a pass.
func TestAReadFailureFailsTheEnd(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]func(r *rig){
		"pane unreadable": func(r *rig) { r.seat.lookErr = boom },
		"typing fails":    func(r *rig) { r.seat.typeErr = boom },
		"typing /exit fails": func(r *rig) {
			r.clearTakes()
			r.seat.typeErrFor = map[string]error{"/exit": boom}
		},
		"screen unreadable after /clear": func(r *rig) {
			r.seat.onType["/clear"] = func(s *seat) { s.lookErr = boom }
		},
		"seat state unreadable after /exit": func(r *rig) {
			r.clearTakes()
			r.seat.goneErr = boom
		},
		"engine unreadable after removal": func(r *rig) {
			r.clearTakes()
			r.exitEnds()
			r.eng.exists = true
			r.eng.afterRemoveErr = boom
		},
		"engine unreadable after exit": func(r *rig) {
			r.clearTakes()
			r.exitEnds()
			r.eng.existsErr = boom
		},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, ready("answer"))
			set(r)
			if _, err := r.end.End(context.Background(), "container-A"); !errors.Is(err, boom) {
				t.Fatalf("err %v, want it to carry the cause", err)
			}
		})
	}
}

// The end stops when told to.
func TestACancelledContextStopsTheEnd(t *testing.T) {
	r := newRig(t, busy("working"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.end.End(ctx, "container-A"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

// A name that could read as an engine option, or none, is refused before anything is typed.
func TestABadContainerNameIsRefusedBeforeAnythingIsTyped(t *testing.T) {
	for _, name := range []string{"", "-f", "--all", "a b", "a/b"} {
		r := newRig(t, ready("answer"))
		if _, err := r.end.End(context.Background(), name); err == nil {
			t.Fatalf("%q was accepted", name)
		}
		if len(r.seat.typed) != 0 {
			t.Fatalf("%q: typed %q", name, r.seat.typed)
		}
	}
}

// An Ender without its clock is an error, not a nil call.
func TestAnEnderWithoutItsClockIsRefused(t *testing.T) {
	r := newRig(t, ready("answer"))
	r.end.Now = nil
	if _, err := r.end.End(context.Background(), "container-A"); err == nil {
		t.Fatal("an Ender with no clock ran")
	}
}

// A box still busy after /clear is waited for, not taken as cleared.
func TestABusyBoxAfterClearIsWaitedFor(t *testing.T) {
	r := newRig(t, ready("answer"))
	r.seat.onType["/clear"] = func(s *seat) { s.looks = []Look{busy("working"), ready("fresh")} }
	r.exitEnds()
	if _, err := r.end.End(context.Background(), "container-A"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.seat.typed, []string{"/clear", "/exit"}) {
		t.Fatalf("typed %q", r.seat.typed)
	}
}
