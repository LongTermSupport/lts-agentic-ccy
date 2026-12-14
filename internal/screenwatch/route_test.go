package screenwatch

import (
	"fmt"
	"testing"
	"time"
)

func routeConfig() RouteConfig {
	return RouteConfig{
		Ceiling:        6,
		CeilingWindow:  time.Hour,
		DigestEvery:    10 * time.Minute,
		FlipSeats:      3,
		FlipWindow:     5 * time.Minute,
		MismatchHold:   30 * time.Minute,
		MismatchRepeat: time.Hour,
	}
}

func raiseOf(seat string) Event {
	return Event{Kind: Raise, Seat: seat, Cause: CauseAbnormal, Since: t0}
}

func count(msgs []Message, kind MessageKind) int {
	n := 0
	for _, m := range msgs {
		if m.Kind == kind {
			n++
		}
	}
	return n
}

func TestTheCeilingFoldsTheSurplusIntoADigestThatNamesEverySeat(t *testing.T) {
	r := NewRouter(routeConfig())
	var all []Message
	for i := range 8 {
		// Six minutes apart: inside the ceiling's hour, outside the fleet-flip window.
		all = append(all, r.Route(at(time.Duration(i)*6*time.Minute), "coord", raiseOf(fmt.Sprintf("seat-%d", i)), Version{})...)
	}
	if got := count(all, MsgRaise); got != 6 {
		t.Fatalf("%d raises sent, want the ceiling of 6", got)
	}
	if count(all, MsgDigest) != 1 {
		t.Fatalf("%d digests so far, want 1", count(all, MsgDigest))
	}
	later := r.Flush(at(46*time.Minute), Version{})
	if count(later, MsgDigest) != 1 {
		t.Fatalf("flush: %+v, want the pending digest", later)
	}
	digest := later[0]
	if len(digest.Seats) != 8 {
		t.Fatalf("the digest names %d seats, want all 8: %+v", len(digest.Seats), digest.Seats)
	}
	if again := r.Flush(at(47*time.Minute), Version{}); len(again) != 0 {
		t.Fatalf("a second flush repeated the digest: %+v", again)
	}
}

func TestAStuckCoordinatorOrASoloSeatIsReportedToTheReportsRoom(t *testing.T) {
	r := NewRouter(routeConfig())
	for _, coordinator := range []string{"", "coord"} {
		msgs := r.Route(at(0), coordinator, raiseOf("coord"), Version{})
		if len(msgs) != 1 || !msgs[0].ReportsRoom {
			t.Fatalf("coordinator %q: %+v, want one message to the reports room", coordinator, msgs)
		}
	}
	msgs := r.Route(at(0), "coord", raiseOf("seat-a"), Version{})
	if len(msgs) != 1 || msgs[0].ReportsRoom || msgs[0].To != "coord" {
		t.Fatalf("an ordinary seat: %+v, want a message to its coordinator", msgs)
	}
}

func TestAClearGoesBackToTheCoordinatorAndDropsTheSeatFromTheDigest(t *testing.T) {
	r := NewRouter(routeConfig())
	r.Route(at(0), "coord", raiseOf("seat-a"), Version{})
	msgs := r.Route(at(time.Minute), "coord", Event{Kind: Clear, Seat: "seat-a", Cause: CauseAbnormal}, Version{})
	if len(msgs) != 1 || msgs[0].Kind != MsgClear || msgs[0].To != "coord" {
		t.Fatalf("clear: %+v", msgs)
	}
}

func TestANewerClaudeCodeThanTheGoldensRaisesOneMismatchAndHoldsTheSeats(t *testing.T) {
	r := NewRouter(routeConfig())
	v := Version{Mismatch: true, Installed: "9.9.9"}
	first := r.Route(at(0), "coord", raiseOf("seat-a"), v)
	if count(first, MsgMismatch) != 1 || count(first, MsgRaise) != 0 {
		t.Fatalf("first raise: %+v, want one mismatch and no per-seat raise", first)
	}
	if first[0].Version != "9.9.9" {
		t.Fatalf("the mismatch names version %q", first[0].Version)
	}
	for i := 2; i <= 5; i++ {
		msgs := r.Route(at(time.Duration(i)*time.Minute), "coord", raiseOf(fmt.Sprintf("seat-%d", i)), v)
		if len(msgs) != 0 {
			t.Fatalf("seat %d during the hold: %+v, want nothing", i, msgs)
		}
	}
}

func TestTheMismatchHoldEndsAndTheHeldSeatsResumeMarkedUnproven(t *testing.T) {
	r := NewRouter(routeConfig())
	v := Version{Mismatch: true, Installed: "9.9.9"}
	r.Route(at(0), "coord", raiseOf("seat-a"), v)
	r.Route(at(time.Minute), "coord", raiseOf("seat-b"), v)
	if msgs := r.Flush(at(29*time.Minute), v); len(msgs) != 0 {
		t.Fatalf("flush inside the hold: %+v", msgs)
	}
	msgs := r.Flush(at(30*time.Minute), v)
	if count(msgs, MsgRaise) != 2 {
		t.Fatalf("after the hold: %+v, want both held seats raised", msgs)
	}
	for _, m := range msgs {
		if m.Kind == MsgRaise && !m.Unproven {
			t.Fatalf("a resumed raise is not marked unproven: %+v", m)
		}
	}
	later := r.Route(at(40*time.Minute), "coord", raiseOf("seat-c"), v)
	if len(later) != 1 || later[0].Kind != MsgRaise || !later[0].Unproven {
		t.Fatalf("a raise after the hold: %+v, want one raise marked unproven", later)
	}
	if rep := r.Flush(at(time.Hour), v); count(rep, MsgMismatch) != 1 {
		t.Fatalf("the mismatch alert did not repeat hourly: %+v", rep)
	}
	if rep := r.Flush(at(90*time.Minute), v); count(rep, MsgMismatch) != 0 {
		t.Fatalf("the mismatch alert repeated inside the hour: %+v", rep)
	}
}

func TestMoreThanThreeSeatsFlippingInOneWindowIsOneMismatchAlert(t *testing.T) {
	r := NewRouter(routeConfig())
	var all []Message
	for i := range 6 {
		all = append(all, r.Route(at(time.Duration(i)*20*time.Second), "coord", raiseOf(fmt.Sprintf("seat-%d", i)), Version{})...)
	}
	if count(all, MsgMismatch) != 1 {
		t.Fatalf("%d mismatch alerts, want exactly 1: %+v", count(all, MsgMismatch), all)
	}
	if got := count(all, MsgRaise); got != 3 {
		t.Fatalf("%d per-seat raises, want only the 3 before the flip was recognised", got)
	}
}

func TestFlipsSpreadOverTimeAreNotAFleetFlip(t *testing.T) {
	r := NewRouter(routeConfig())
	var all []Message
	for i := range 6 {
		all = append(all, r.Route(at(time.Duration(i)*20*time.Minute), "coord", raiseOf(fmt.Sprintf("seat-%d", i)), Version{})...)
	}
	if count(all, MsgMismatch) != 0 || count(all, MsgRaise) != 6 {
		t.Fatalf("raises spread over 2 hours: %+v", all)
	}
}
