package screenwatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeFailures struct {
	polled Polled
	err    error
	calls  int
}

func (f *fakeFailures) Poll(context.Context, time.Time) (Polled, error) {
	f.calls++
	return f.polled, f.err
}

type warnings struct{ lines []string }

func (w *warnings) warn(line string) { w.lines = append(w.lines, line) }

func loopWithFailures(t *testing.T, panes map[string]string, failures *fakeFailures, w *warnings, bus *fakeBus) *Loop {
	t.Helper()
	l := newLoop(t, fakeScreens{panes: panes}, bus, &fakeStamp{})
	l.deps.Failures = failures
	l.deps.Warn = w.warn
	return l
}

func TestAFailedDeliveryToASeatOnAnAbnormalScreenRaisesAtOnceNotAfterTheHold(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{polled: Polled{Failures: []SeatFailure{{Session: "seat-a", Seat: "worker.7+host.podman", Reason: "bounced", Item: "i-1"}}}}
	l := loopWithFailures(t, map[string]string{"seat-a": dialogPane}, failures, w, bus)
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 1 || bus.notices[0].Kind != NoticeStuck {
		t.Fatalf("notices %+v, want the raise on the first sample", bus.notices)
	}
}

func TestWithoutAFailedDeliveryTheFirstSampleOnlyWaits(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	l := loopWithFailures(t, map[string]string{"seat-a": dialogPane}, &fakeFailures{}, w, bus)
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 0 {
		t.Fatalf("notices %+v", bus.notices)
	}
}

func TestAFailedDeliveryToASeatOnANormalScreenRaisesNothing(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{polled: Polled{Failures: []SeatFailure{{Session: "seat-a", Item: "i-1"}}}}
	l := loopWithFailures(t, map[string]string{"seat-a": box("● done")}, failures, w, bus)
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 0 {
		t.Fatalf("notices %+v: a bounce is only a reason to look, never a verdict", bus.notices)
	}
}

func TestAFeedThatFailsIsAnErrorButTheSeatsAreStillRead(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{err: errors.New("verb hung")}
	l := loopWithFailures(t, map[string]string{"seat-a": dialogPane}, failures, w, bus)
	stamp, isFake := l.deps.Stamp.(*fakeStamp)
	if !isFake {
		t.Fatalf("the loop's stamp is %T, want the fake", l.deps.Stamp)
	}
	err := l.Step(context.Background(), at(0))
	if err == nil || !strings.Contains(err.Error(), "verb hung") {
		t.Fatalf("err %v, want the feed failure", err)
	}
	if len(stamp.at) != 1 {
		t.Fatalf("a failed feed stopped the cycle: %d stamps", len(stamp.at))
	}
}

func TestAFeedThatReportsAFailureAndAnErrorKeepsTheFailureAndSaysTheError(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{
		polled: Polled{Failures: []SeatFailure{{Session: "seat-a", Item: "i-1"}}},
		err:    errors.New("team team-b: verb hung"),
	}
	l := loopWithFailures(t, map[string]string{"seat-a": dialogPane}, failures, w, bus)
	err := l.Step(context.Background(), at(0))
	if err == nil || !strings.Contains(err.Error(), "team-b") {
		t.Fatalf("err %v, want the failing team said", err)
	}
	if len(bus.notices) != 1 || bus.notices[0].Kind != NoticeStuck {
		t.Fatalf("notices %+v: one broken team's feed must not discard what the healthy teams reported", bus.notices)
	}
}

func TestRejectedAndUnmappedRecordsAreSaidNotSwallowed(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{polled: Polled{Rejected: 2, Unmapped: []string{"guest.3+host.lxc"}}}
	l := loopWithFailures(t, map[string]string{"seat-a": box("● done")}, failures, w, bus)
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(w.lines, "\n")
	if !strings.Contains(joined, "2 failed-delivery records") || !strings.Contains(joined, "guest.3+host.lxc") {
		t.Fatalf("warnings %q", joined)
	}
}

func TestAFeedWithNoWarnSinkDoesNotPanic(t *testing.T) {
	failures := &fakeFailures{polled: Polled{Rejected: 1, Unmapped: []string{"guest.3+host.lxc"}}}
	l := NewLoop(Deps{
		Seats:    fakeSeats{seats: []Seat{{Name: "seat-a", Team: "team-a", ID: "id-a", StartedAt: t0.Add(-time.Hour)}}},
		Screens:  fakeScreens{panes: map[string]string{"seat-a": box("● done")}},
		Bus:      &fakeBus{},
		Version:  fakeVersion{},
		Stamp:    &fakeStamp{},
		State:    &memState{},
		Failures: failures,
	}, testConfig(), routeConfig())
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedDeliveryDuringALongTurnDoesNotRaiseAStalledSeat(t *testing.T) {
	bus, w := &fakeBus{}, &warnings{}
	failures := &fakeFailures{polled: Polled{Failures: []SeatFailure{{Session: "seat-a", Item: "i-1"}}}}
	busy := "✻ Working… (5s · esc to interrupt)\n" + box("")
	l := loopWithFailures(t, map[string]string{"seat-a": busy}, failures, w, bus)
	for d := time.Duration(0); d < 5*time.Minute; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	if len(bus.notices) != 0 {
		t.Fatalf("notices %+v: a bounce in the middle of a turn is expected, and urgency must not shorten the stalled window", bus.notices)
	}
}

func TestNoFeedMeansNoPoll(t *testing.T) {
	bus := &fakeBus{}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": box("● done")}}, bus, &fakeStamp{})
	l.deps.Warn = func(string) {}
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
}
