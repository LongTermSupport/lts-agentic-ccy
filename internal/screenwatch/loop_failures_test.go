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
	stamp := l.deps.Stamp.(*fakeStamp)
	err := l.Step(context.Background(), at(0))
	if err == nil || !strings.Contains(err.Error(), "verb hung") {
		t.Fatalf("err %v, want the feed failure", err)
	}
	if len(stamp.at) != 1 {
		t.Fatalf("a failed feed stopped the cycle: %d stamps", len(stamp.at))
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

func TestNoFeedMeansNoPoll(t *testing.T) {
	bus := &fakeBus{}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": box("● done")}}, bus, &fakeStamp{})
	l.deps.Warn = func(string) {}
	if err := l.Step(context.Background(), at(0)); err != nil {
		t.Fatal(err)
	}
}
