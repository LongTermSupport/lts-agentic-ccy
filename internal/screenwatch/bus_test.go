package screenwatch

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

type fakeBus struct {
	said     []sent
	reported []string
	failWith error
}

type sent struct{ to, text string }

func (b *fakeBus) Say(to, text string) error {
	if b.failWith != nil {
		return b.failWith
	}
	b.said = append(b.said, sent{to, text})
	return nil
}

func (b *fakeBus) Report(text string) error {
	if b.failWith != nil {
		return b.failWith
	}
	b.reported = append(b.reported, text)
	return nil
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func TestARaiseIsAWarnLineThenKeyValueLines(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "coord", Seat: "seat-a", Cause: CauseAbnormal, Since: t0}
	text := Format(m, at(12*time.Minute), Detail{Excerpt: screen.NewExcerpt(screen.Abnormal, "Do you want to proceed?\n")})
	if got := firstLine(text); got != "WARN seat-a: not on a normal screen for 12m" {
		t.Fatalf("first line %q", got)
	}
	for _, want := range []string{"cause: abnormal", "screen: abnormal: Do you want to proceed?", "since: 2026-12-14T12:00:00Z"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "unproven") {
		t.Errorf("a proven raise says unproven:\n%s", text)
	}
}

func TestAnUnprovenRaiseSaysSo(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "coord", Seat: "seat-a", Cause: CauseAbnormal, Since: t0, Unproven: true}
	if text := Format(m, at(time.Minute), Detail{}); !strings.Contains(text, "classifier unproven for this Claude Code") {
		t.Fatalf("no unproven note:\n%s", text)
	}
}

func TestAUsageLimitNamesTheSeatAndTheResetTime(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "coord", Seat: "seat-a", Cause: CauseUsageLimit, Since: t0}
	text := Format(m, at(time.Minute), Detail{Reset: "3pm (UTC)"})
	if got := firstLine(text); got != "WARN seat-a: usage limit reached" {
		t.Fatalf("first line %q", got)
	}
	if !strings.Contains(text, "resets: 3pm (UTC)") || !strings.Contains(text, "no relaunch") {
		t.Fatalf("the notice lacks the reset time or the no-relaunch note:\n%s", text)
	}
	if text := Format(m, at(time.Minute), Detail{}); !strings.Contains(text, "resets: not shown on the screen") {
		t.Fatalf("an unreadable reset time is not said so:\n%s", text)
	}
}

func TestADigestNamesEverySeatAndAMismatchNamesTheVersion(t *testing.T) {
	d := Message{Kind: MsgDigest, To: "coord", Seats: []SeatLine{{"seat-a", CauseAbnormal}, {"seat-b", CauseUsageLimit}}}
	text := Format(d, at(0), Detail{})
	if firstLine(text) != "WARN digest: 2 seats not on a normal screen" || !strings.Contains(text, "seat-a: abnormal") || !strings.Contains(text, "seat-b: usage-limit") {
		t.Fatalf("digest:\n%s", text)
	}
	mm := Message{Kind: MsgMismatch, To: "coord", Version: "9.9.9"}
	if got := firstLine(Format(mm, at(0), Detail{})); got != "WARN classifier mismatch for Claude Code 9.9.9: per-seat raises held" {
		t.Fatalf("mismatch line %q", got)
	}
}

func TestAClearIsAnInfoLine(t *testing.T) {
	m := Message{Kind: MsgClear, To: "coord", Seat: "seat-a", Since: t0}
	if got := firstLine(Format(m, at(time.Minute), Detail{})); got != "INFO seat-a: back on a normal screen" {
		t.Fatalf("clear line %q", got)
	}
}

func TestDeliverGoesToTheCoordinatorOrTheReportsRoom(t *testing.T) {
	bus := &fakeBus{}
	if err := Deliver(bus, Message{Kind: MsgRaise, To: "coord", Seat: "s", Since: t0}, at(time.Minute), Detail{}); err != nil {
		t.Fatal(err)
	}
	if err := Deliver(bus, Message{Kind: MsgRaise, ReportsRoom: true, Seat: "s", Since: t0}, at(time.Minute), Detail{}); err != nil {
		t.Fatal(err)
	}
	if len(bus.said) != 1 || bus.said[0].to != "coord" || len(bus.reported) != 1 {
		t.Fatalf("said %+v, reported %+v", bus.said, bus.reported)
	}
}

func TestADeliveryThatFailsIsAnErrorNotASkip(t *testing.T) {
	bus := &fakeBus{failWith: errors.New("bus down")}
	err := Deliver(bus, Message{Kind: MsgRaise, To: "coord", Seat: "s", Since: t0}, at(time.Minute), Detail{})
	if err == nil || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("err %v, want the bus error carried", err)
	}
}
