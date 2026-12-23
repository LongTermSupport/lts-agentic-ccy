package restartvm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeCalendar answers each calendar expression with the elapses it was given at or after the
// base time, up to n of them, as systemd would; an expression in failing is an error.
type fakeCalendar struct {
	elapses map[string][]time.Time
	failing map[string]error
}

func (f fakeCalendar) Elapses(_ context.Context, calendar string, base time.Time, n int) ([]time.Time, error) {
	if err := f.failing[calendar]; err != nil {
		return nil, err
	}
	var out []time.Time
	for _, at := range f.elapses[calendar] {
		if !at.Before(base) && len(out) < n {
			out = append(out, at)
		}
	}
	return out, nil
}

var noon = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func at(h, m int) time.Time { return time.Date(2026, 12, 16, h, m, 0, 0, time.UTC) }

func timing() RebootTiming {
	return RebootTiming{Now: noon, Step: 5 * time.Minute, Horizon: 3 * time.Hour, Budget: 10 * time.Minute}
}

func TestTimingThatCannotMoveForwardIsRefusedNotLoopedOrDividedBy(t *testing.T) {
	for name, bad := range map[string]RebootTiming{
		"no step":         {Now: noon, Step: 0, Horizon: time.Hour, Budget: time.Minute},
		"no horizon":      {Now: noon, Step: time.Minute, Horizon: 0, Budget: time.Minute},
		"negative budget": {Now: noon, Step: time.Minute, Horizon: time.Hour, Budget: -time.Minute},
	} {
		if _, err := ChooseRebootTime(context.Background(), nil, fakeCalendar{}, bad); err == nil {
			t.Errorf("%s: a timing that cannot be searched must be refused", name)
		}
	}
}

func TestWithNoWindowTheRebootIsNowBecauseTheWindDownBeginsAtOnce(t *testing.T) {
	got, err := ChooseRebootTime(context.Background(), nil, fakeCalendar{}, timing())

	if err != nil || !got.Equal(noon) {
		t.Fatalf("got %v, %v, want now", got, err)
	}
}

func TestAWindowStartingInsideTheBudgetFromNowBlocksNowEvenThoughItHasNotStarted(t *testing.T) {
	windows := []Window{{Name: "sweep", Calendar: "c", Duration: time.Minute}}
	cal := fakeCalendar{elapses: map[string][]time.Time{"c": {at(12, 3)}}}

	got, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	// The wind-down starts at 12:00 and the reboot is due within the 10 minute budget, which
	// takes in 12:03: the first clear step is 12:05.
	if err != nil || !got.Equal(at(12, 5)) {
		t.Fatalf("got %v, %v, want 12:05", got, err)
	}
}

func TestARebootWaitsForAWindowToEndAndItsMargin(t *testing.T) {
	windows := []Window{{Name: "sweep", Calendar: "c", Duration: 30 * time.Minute, Margin: 10 * time.Minute}}
	cal := fakeCalendar{elapses: map[string][]time.Time{"c": {at(12, 10)}}}

	got, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	// The window runs 12:10 to 12:40 and keeps 10 minutes clear after: the reboot, which needs 10
	// minutes itself, may start from 12:50.
	if err != nil || !got.Equal(at(12, 50)) {
		t.Fatalf("got %v, %v, want 12:50", got, err)
	}
}

func TestARebootBeforeAWindowKeepsItsMarginAndItsOwnBudgetClearOfIt(t *testing.T) {
	windows := []Window{{Name: "sweep", Calendar: "c", Duration: 5 * time.Minute, Margin: 11 * time.Minute}}
	cal := fakeCalendar{elapses: map[string][]time.Time{"c": {at(12, 20)}}}

	got, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	// 12:00 plus the 10 minute budget would reach 12:10, inside the 11 minutes kept before 12:20.
	if err != nil || got.Before(at(12, 30)) {
		t.Fatalf("got %v, %v: a reboot that would run into the margin must wait", got, err)
	}
}

func TestAWindowThatStartedBeforeNowAndIsStillRunningBlocks(t *testing.T) {
	windows := []Window{{Name: "backup", Calendar: "c", Duration: 60 * time.Minute}}
	cal := fakeCalendar{elapses: map[string][]time.Time{"c": {at(11, 30)}}}

	got, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	if err != nil || got.Before(at(12, 30)) {
		t.Fatalf("got %v, %v: a window that runs until 12:30 blocks the steps before it", got, err)
	}
}

func TestEveryWindowIsKeptOutOfNotOnlyTheFirst(t *testing.T) {
	windows := []Window{
		{Name: "a", Calendar: "ca", Duration: 20 * time.Minute},
		{Name: "b", Calendar: "cb", Duration: 20 * time.Minute},
	}
	cal := fakeCalendar{elapses: map[string][]time.Time{"ca": {at(12, 0)}, "cb": {at(12, 25)}}}

	got, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	if err != nil || got.Before(at(12, 45)) {
		t.Fatalf("got %v, %v: the gap between the two windows is too short for the budget", got, err)
	}
}

func TestWhenNoGapExistsInTheHorizonTheRunRefusesAndNamesTheWindow(t *testing.T) {
	windows := []Window{{Name: "failover", Calendar: "c", Duration: 5 * time.Hour}}
	cal := fakeCalendar{elapses: map[string][]time.Time{"c": {at(11, 0)}}}

	_, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	if !errors.Is(err, ErrNoRebootGap) || !strings.Contains(err.Error(), "failover") {
		t.Fatalf("err = %v, want ErrNoRebootGap naming the window", err)
	}
}

func TestACalendarThatCannotBeReadRefusesInsteadOfGuessingAGap(t *testing.T) {
	windows := []Window{{Name: "sweep", Calendar: "bad", Duration: time.Minute}}
	cal := fakeCalendar{failing: map[string]error{"bad": errors.New("unparseable")}}

	_, err := ChooseRebootTime(context.Background(), windows, cal, timing())

	if err == nil || errors.Is(err, ErrNoRebootGap) || !strings.Contains(err.Error(), "sweep") {
		t.Fatalf("err = %v, want a failure naming the window that could not be read", err)
	}
}

func TestAWindowWhoseElapsesRunOutBeforeTheHorizonCannotBeJudgedAndRefuses(t *testing.T) {
	// A window that fires every second exhausts the elapses asked for long before the horizon.
	var many []time.Time
	for s := 0; s < 400; s++ {
		many = append(many, noon.Add(time.Duration(s)*time.Second))
	}
	windows := []Window{{Name: "busy", Calendar: "c", Duration: time.Second}}

	_, err := ChooseRebootTime(context.Background(), windows, fakeCalendar{elapses: map[string][]time.Time{"c": many}}, timing())

	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("err = %v: a window that cannot be judged to the horizon must refuse", err)
	}
}
