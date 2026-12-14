package screenwatch

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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

func lines(n Notice) string { return strings.Join(n.Lines, "|") }

func TestAStuckSeatIsOneNoticeOfTheKeysTheVerbTakesAndNothingFromTheScreen(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "team-a", SeatID: "worker.7+host", Seat: "seat-a", Cause: CauseAbnormal, Since: t0}
	n := Format(m, at(12*time.Minute), Detail{})
	if n.Kind != NoticeStuck || n.Seat != "worker.7+host" || n.Team != "team-a" {
		t.Fatalf("notice %+v", n)
	}
	if got := lines(n); got != "cause: abnormal|class: abnormal|since: 12m" {
		t.Fatalf("lines %q", got)
	}
	if want := "stuck-" + strconv.FormatInt(t0.Unix(), 10) + "-team-a-worker.7-host"; n.ID != want {
		t.Fatalf("episode id %q, want %q: scoped by kind and team, then the seat, in letters digits . _ -", n.ID, want)
	}
	long := Format(Message{Kind: MsgRaise, To: "team-a", SeatID: strings.Repeat("h", 120), Cause: CauseAbnormal, Since: t0}, at(time.Minute), Detail{})
	if len(long.ID) != 80 {
		t.Fatalf("id %q is %d characters, want it cut to 80", long.ID, len(long.ID))
	}
	other := Format(Message{Kind: MsgRaise, To: "team-a", SeatID: strings.Repeat("h", 119) + "x", Cause: CauseAbnormal, Since: t0}, at(time.Minute), Detail{})
	if other.ID == long.ID {
		t.Fatalf("two handles that differ only past the cut share the id %q", long.ID)
	}
}

func TestAReminderIsAnotherStuckOfTheSameEpisode(t *testing.T) {
	raise := Format(Message{Kind: MsgRaise, To: "team-a", SeatID: "w", Cause: CauseAbnormal, Since: t0}, at(time.Hour), Detail{})
	remind := Format(Message{Kind: MsgRemind, To: "team-a", SeatID: "w", Cause: CauseAbnormal, Since: t0, Unproven: true}, at(time.Hour), Detail{})
	if lines(raise) != lines(remind) || raise.ID != remind.ID {
		t.Fatalf("raise %q, reminder %q: a reminder and an unproven raise carry no key of their own", lines(raise), lines(remind))
	}
}

// The closed sets of teamchat's notice verb, from its Plan 00019 (commit f8ad678 of the teamchat
// repository, ci/plan-19-notice, key table): copied here, so that a value Format can emit outside
// them fails a test and not a notice, which the verb would refuse whole. Check them again when
// teamchat changes its sets.
var (
	verbCauses  = []string{"unreadable", "prompt", "usage-limit", "abnormal", "stalled"}
	verbClasses = []string{"normal", "abnormal", "usage-limit", "ended", "launcher-prompt", "unreadable"}
)

// outsideTheVerbsSets is what a notice's lines hold that the verb's closed sets do not.
func outsideTheVerbsSets(n Notice) []string {
	var outside []string

	for _, line := range n.Lines {
		key, value, found := strings.Cut(line, ": ")
		switch {
		case !found:
			outside = append(outside, line)
		case key == "cause" && !slices.Contains(verbCauses, value):
			outside = append(outside, line)
		case (key == "class" || key == "now" || key == "was") && !slices.Contains(verbClasses, value):
			outside = append(outside, line)
		}
	}

	return outside
}

func TestEveryCauseAndClassFormatCanEmitIsInTheVerbsClosedSets(t *testing.T) {
	for _, cause := range []Cause{CauseUnreadable, CausePrompt, CauseUsageLimit, CauseAbnormal, CauseStalled} {
		for _, kind := range []MessageKind{MsgRaise, MsgRemind, MsgClear} {
			for _, ended := range []bool{false, true} {
				n := Format(Message{Kind: kind, To: "t", SeatID: "w", Cause: cause, Since: t0, Ended: ended}, at(time.Minute), Detail{})
				if outside := outsideTheVerbsSets(n); len(outside) != 0 {
					t.Errorf("%s %s ended=%v: %q is not in the verb's sets", kind, cause, ended, outside)
				}
			}
		}
	}
}

func TestADigestNamesOnlySeatsWithAHandleAndCountsThemAll(t *testing.T) {
	n := Format(Message{Kind: MsgDigest, To: "t", Seats: []SeatLine{{"", CauseAbnormal}, {"worker.2+host", CauseAbnormal}}}, at(0), Detail{})
	if lines(n) != "count: 2|seat: worker.2+host" {
		t.Fatalf("digest %q: a seat with no handle is counted, never a blank seat line", lines(n))
	}
}

func TestAResetThatIsNotATimeIsLeftOutWhateverTheCaller(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "t", SeatID: "w", Cause: CauseUsageLimit, Since: t0}
	for _, bad := range []string{"tomorrow-ish", "3pm (Europe)", strings.Repeat("a", 41), "3pm\nseat: x"} {
		if got := lines(Format(m, at(time.Minute), Detail{Reset: bad})); got != "class: usage-limit|since: 1m" {
			t.Errorf("reset %q gave %q: only a time in the shared pattern rides", bad, got)
		}
	}
}

func TestEachCauseIsTheScreenClassItCountsAs(t *testing.T) {
	for cause, class := range map[Cause]string{
		CauseUnreadable: "unreadable", CausePrompt: "launcher-prompt", CauseAbnormal: "abnormal", CauseStalled: "normal",
	} {
		n := Format(Message{Kind: MsgRaise, To: "t", SeatID: "w", Cause: cause, Since: t0}, at(time.Minute), Detail{})
		want := string(cause)
		if cause == CausePrompt {
			want = "prompt"
		}
		if !hasLine(n, "class: "+class) || !hasLine(n, "cause: "+want) {
			t.Errorf("%s: lines %q, want class %s", cause, lines(n), class)
		}
	}
}

func TestAUsageLimitCarriesTheResetAsTheScreenShowsItOrNone(t *testing.T) {
	m := Message{Kind: MsgRaise, To: "team-a", SeatID: "w", Cause: CauseUsageLimit, Since: t0}
	n := Format(m, at(2*time.Hour), Detail{Reset: "3pm (UTC)"})
	if n.Kind != NoticeUsageLimit || lines(n) != "class: usage-limit|since: 2h|reset: 3pm (UTC)" {
		t.Fatalf("notice %+v: the reset is not converted to a date", n)
	}
	if n := Format(m, at(30*time.Second), Detail{}); lines(n) != "class: usage-limit|since: 30s" {
		t.Fatalf("an absent reset is a missing line, not a word: %q", lines(n))
	}
}

func TestADigestIsTheTrueCountAndAtMostFortyHandles(t *testing.T) {
	d := Message{Kind: MsgDigest, To: "team-a", Seats: []SeatLine{{"worker.1+host", CauseAbnormal}, {"worker.2+host", CauseUsageLimit}}}
	n := Format(d, at(0), Detail{})
	if n.Kind != NoticeDigest || n.Seat != "" || lines(n) != "count: 2|seat: worker.1+host|seat: worker.2+host" {
		t.Fatalf("digest %+v", n)
	}

	var many []SeatLine
	for i := range 55 {
		many = append(many, SeatLine{"worker." + strconv.Itoa(i) + "+host", CauseAbnormal})
	}
	n = Format(Message{Kind: MsgDigest, To: "t", Seats: many}, at(0), Detail{})
	if !hasLine(n, "count: 55") || len(n.Lines) != 41 || len(n.Text()) > 4096 {
		t.Fatalf("%d lines, %d bytes, want the count 55 and 40 handles within 4 KiB", len(n.Lines), len(n.Text()))
	}
	if err := Deliver(context.Background(), &fakeBus{}, Message{Kind: MsgDigest, To: "t", Seats: many}, at(0), Detail{}); err != nil {
		t.Fatalf("a full digest is within its own limits: %v", err)
	}
}

func TestAMismatchNamesTheVersionOnlyWhenItIsDigitsAndDots(t *testing.T) {
	n := Format(Message{Kind: MsgMismatch, To: "team-a", Version: "9.9.9"}, at(0), Detail{})
	if n.Kind != NoticeMismatch || n.Seat != "" || lines(n) != "class: abnormal|version: 9.9.9" {
		t.Fatalf("mismatch %+v", n)
	}
	for _, v := range []string{"", "9.9.9 (build x)", "v1.0", "1.2.3\nseat: x"} {
		if got := lines(Format(Message{Kind: MsgMismatch, To: "t", Version: v}, at(0), Detail{})); got != "class: abnormal" {
			t.Errorf("version %q gave %q: only digits and dots ride", v, got)
		}
	}
}

func TestAClearOfASessionThatEndedSaysItEndedNotThatItIsBack(t *testing.T) {
	n := Format(Message{Kind: MsgClear, To: "t", SeatID: "w", Cause: CauseAbnormal, Since: t0, Ended: true}, at(time.Minute), Detail{})
	if lines(n) != "cause: abnormal|now: ended|was: abnormal|since: 1m" {
		t.Fatalf("lines %q", lines(n))
	}
	back := Format(Message{Kind: MsgClear, To: "t", SeatID: "w", Cause: CauseAbnormal, Since: t0}, at(time.Minute), Detail{})
	if !hasLine(back, "now: normal") {
		t.Fatalf("lines %q", lines(back))
	}
}

func TestAClearIsTheClearedKind(t *testing.T) {
	n := Format(Message{Kind: MsgClear, To: "team-a", SeatID: "w", Cause: CauseAbnormal, Since: t0}, at(time.Minute), Detail{})
	if n.Kind != NoticeCleared || n.Seat != "w" {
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
