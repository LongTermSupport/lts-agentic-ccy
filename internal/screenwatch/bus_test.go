package screenwatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

type fakeBus struct {
	notices  []Notice
	failWith error
}

func (b *fakeBus) Notify(_ context.Context, n Notice) error {
	if b.failWith != nil {
		return b.failWith
	}
	b.notices = append(b.notices, n)
	return nil
}

func hasLine(n Notice, line string) bool {
	for _, l := range n.Lines {
		if l == line {
			return true
		}
	}
	return false
}

func TestAStuckSeatIsOneNoticeOfKeyValueLinesWithItsExcerpt(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "team-a", SeatID: "worker.7+host", Seat: "seat-a", Cause: CauseAbnormal, Since: t0}
	n := Format(m, at(12*time.Minute), Detail{Excerpt: screen.NewExcerpt(screen.Abnormal, "Do you want to proceed?\n")})
	if n.Kind != NoticeStuck || n.Seat != "worker.7+host" || n.Team != "team-a" {
		t.Fatalf("notice %+v", n)
	}
	for _, want := range []string{"cause: abnormal", "held: 12m", "since: 2026-12-14T12:00:00Z", "screen: abnormal: Do you want to proceed?"} {
		if !hasLine(n, want) {
			t.Errorf("missing %q in %q", want, n.Lines)
		}
	}
	if len(n.Lines) > 8 || len(n.Text()) > 1024 {
		t.Fatalf("a notice is at most 8 lines and 1 KiB: %d lines, %d bytes", len(n.Lines), len(n.Text()))
	}
}

func TestAReminderSaysSoAndAnUnprovenRaiseSaysSo(t *testing.T) {
	m := Message{Kind: MsgRemind, To: "team-a", SeatID: "w", Cause: CauseAbnormal, Since: t0, Unproven: true}
	n := Format(m, at(time.Hour), Detail{})
	if !hasLine(n, "reminder: yes") || !hasLine(n, "classifier: unproven for this Claude Code") {
		t.Fatalf("lines %q", n.Lines)
	}
}

func TestAUsageLimitCarriesTheResetAsATimeOrSaysItIsNotKnown(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "team-a", SeatID: "w", Cause: CauseUsageLimit, Since: t0}
	n := Format(m, at(time.Minute), Detail{Reset: "3pm (UTC)"})
	if n.Kind != NoticeUsageLimit || !hasLine(n, "reset: 2026-12-14T15:00:00Z") {
		t.Fatalf("notice %+v", n)
	}
	if n := Format(m, at(time.Minute), Detail{}); !hasLine(n, "reset: unknown") {
		t.Fatalf("an absent reset is not said so: %q", n.Lines)
	}
	if n := Format(m, at(time.Minute), Detail{Reset: "Mon 9:00am"}); !hasLine(n, "reset: unknown") {
		t.Fatalf("a reset that is not a time of day must not be guessed: %q", n.Lines)
	}
}

func TestAResetOfADayTimeAlreadyPastTodayIsTomorrow(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "t", SeatID: "w", Cause: CauseUsageLimit, Since: t0}
	n := Format(m, at(0), Detail{Reset: "11am (UTC)"})
	if !hasLine(n, "reset: 2026-12-15T11:00:00Z") {
		t.Fatalf("lines %q", n.Lines)
	}
}

func TestADigestAndAMismatchHaveNoSeat(t *testing.T) {
	d := Message{Kind: MsgDigest, To: "team-a", Seats: []SeatLine{{"seat-a", CauseAbnormal}, {"seat-b", CauseUsageLimit}}}
	n := Format(d, at(0), Detail{})
	if n.Kind != NoticeDigest || n.Seat != "" || !hasLine(n, "seats: 2") || !hasLine(n, "seat-a: abnormal") || !hasLine(n, "seat-b: usage-limit") {
		t.Fatalf("digest %+v", n)
	}
	mm := Message{Kind: MsgMismatch, To: "team-a", Version: "9.9.9"}
	n = Format(mm, at(0), Detail{})
	if n.Kind != NoticeMismatch || n.Seat != "" || !hasLine(n, "claude-code: 9.9.9") {
		t.Fatalf("mismatch %+v", n)
	}
}

func TestADigestOfManySeatsStaysInsideTheNoticeLimits(t *testing.T) {
	var seats []SeatLine
	for i := range 40 {
		seats = append(seats, SeatLine{strings.Repeat("s", 20) + string(rune('a'+i%26)), CauseAbnormal})
	}
	n := Format(Message{Kind: MsgDigest, To: "t", Seats: seats}, at(0), Detail{})
	if len(n.Lines) > 8 || len(n.Text()) > 1024 {
		t.Fatalf("%d lines, %d bytes", len(n.Lines), len(n.Text()))
	}
	if !hasLine(n, "seats: 40") {
		t.Fatalf("the count is not kept: %q", n.Lines)
	}
}

func TestAClearOfASessionThatEndedSaysItEndedNotThatItIsBack(t *testing.T) {
	n := Format(Message{Kind: MsgClear, To: "t", SeatID: "w", Cause: CauseAbnormal, Since: t0, Ended: true}, at(time.Minute), Detail{})
	if !hasLine(n, "now: session ended") || hasLine(n, "now: back on a normal screen") {
		t.Fatalf("lines %q", n.Lines)
	}
}

func TestAClearIsTheClearedKind(t *testing.T) {
	n := Format(Message{Kind: MsgClear, To: "team-a", SeatID: "w", Cause: CauseAbnormal, Since: t0}, at(time.Minute), Detail{})
	if n.Kind != NoticeCleared || n.Seat != "w" || !hasLine(n, "was: abnormal") {
		t.Fatalf("clear %+v", n)
	}
}

func TestDeliverHandsTheNoticeToTheBusAndAFailureIsAnError(t *testing.T) {
	bus := &fakeBus{}
	if err := Deliver(context.Background(), bus, Message{Kind: MsgRaise, To: "team-a", SeatID: "w", Seat: "s", Since: t0}, at(time.Minute), Detail{}); err != nil {
		t.Fatal(err)
	}
	if len(bus.notices) != 1 || bus.notices[0].Seat != "w" {
		t.Fatalf("notices %+v", bus.notices)
	}
	bus.failWith = errors.New("bus down")
	err := Deliver(context.Background(), bus, Message{Kind: MsgRaise, To: "team-a", SeatID: "w", Seat: "s", Since: t0}, at(time.Minute), Detail{})
	if err == nil || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("err %v, want the bus error carried", err)
	}
}
