package screenwatch

import (
	"fmt"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

func TestAFleetOnTheLimitScreenIsSixNoticesAndNoMismatch(t *testing.T) {
	r := NewRouter(routeConfig())
	var all []Message
	for i := range 6 {
		ev := Event{Kind: Raise, Seat: fmt.Sprintf("seat-%d", i), Cause: CauseUsageLimit, Since: t0}
		all = append(all, r.Route(at(time.Duration(i)*20*time.Second), "coord", ev, Version{})...)
	}
	if count(all, MsgMismatch) != 0 || count(all, MsgRaise) != 6 {
		t.Fatalf("%d raises and %d mismatches, want 6 and none: an account limit is not a new Claude Code", count(all, MsgRaise), count(all, MsgMismatch))
	}
}

func TestASeatThatLeftTheRegistryIsClearedToItsCoordinatorAndDroppedFromDigests(t *testing.T) {
	r := NewRouter(routeConfig())
	ev := raiseOf("seat-a")
	ev.ID = "id-a"
	if got := r.Route(at(0), "coord", ev, Version{}); count(got, MsgRaise) != 1 {
		t.Fatalf("raise: %+v", got)
	}
	gone := r.Forget("seat-a")
	if len(gone) != 1 || gone[0].Kind != MsgClear || gone[0].SeatID != "id-a" || gone[0].To != "coord" || !gone[0].Ended {
		t.Fatalf("forget: %+v, want one clear to the coordinator", gone)
	}
	if left := r.raised["coord"]; len(left) != 0 {
		t.Fatalf("still raised: %v", left)
	}
	if again := r.Forget("seat-a"); len(again) != 0 {
		t.Fatalf("forgetting twice sent %+v", again)
	}
}

func TestASeatOnlyInADigestGetsItsClear(t *testing.T) {
	r := NewRouter(routeConfig())
	var all []Message
	for i := range 8 {
		ev := raiseOf(fmt.Sprintf("seat-%d", i))
		ev.ID = fmt.Sprintf("id-%d", i)
		all = append(all, r.Route(at(time.Duration(i)*6*time.Minute), "coord", ev, Version{})...)
	}
	r.Flush(at(46*time.Minute), Version{})
	clear := r.Route(at(50*time.Minute), "coord", Event{Kind: Clear, Seat: "seat-7", ID: "id-7", Cause: CauseAbnormal, Since: t0}, Version{})
	if len(clear) != 1 || clear[0].Kind != MsgClear || clear[0].Seat != "seat-7" {
		t.Fatalf("clear of a digested seat: %+v, want one clear", clear)
	}
}

func TestTheClearOfAnEpisodeThatEndedCarriesTheEnd(t *testing.T) {
	m := NewMachine(testConfig())
	for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second, 60 * time.Second} {
		m.Observe(abnormal("seat-a", at(d)))
	}
	ended := func(d time.Duration) Sample {
		return Sample{Seat: "seat-a", At: at(d), Readable: true, Class: screen.Ended, StartedAt: t0.Add(-time.Hour)}
	}
	m.Observe(ended(80 * time.Second))
	ev := m.Observe(ended(100 * time.Second))
	if len(ev) != 1 || ev[0].Kind != Clear || !ev[0].Ended {
		t.Fatalf("got %+v, want a clear marked ended", ev)
	}
}

func TestABusyScreenWithAnEmptyProgressLineIsNotStalledAtOnce(t *testing.T) {
	m := NewMachine(testConfig())
	busy := func(d time.Duration) Sample {
		return Sample{Seat: "seat-a", At: at(d), Readable: true, Class: screen.Normal, Busy: true, BusyLine: "", StartedAt: t0.Add(-time.Hour)}
	}
	for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second} {
		if ev := m.Observe(busy(d)); len(ev) != 0 {
			t.Fatalf("at %v: %+v, want nothing", d, ev)
		}
	}
	ev := m.Observe(busy(10 * time.Minute))
	if len(ev) != 1 || ev[0].Cause != CauseStalled || ev[0].Since != t0 {
		t.Fatalf("after the stalled hold: %+v, want a stalled raise since the first busy sample", ev)
	}
}

func TestAForgottenSeatStartsAgainWithNoEpisode(t *testing.T) {
	m := NewMachine(testConfig())
	for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second, 60 * time.Second} {
		m.Observe(abnormal("seat-a", at(d)))
	}
	m.Forget("seat-a")
	if got := m.Seats(); len(got) != 0 {
		t.Fatalf("seats %v, want none", got)
	}
	if ev := m.Observe(abnormal("seat-a", at(80*time.Second))); len(ev) != 0 {
		t.Fatalf("a forgotten seat raised at once: %+v", ev)
	}
}
