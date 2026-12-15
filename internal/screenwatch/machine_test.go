package screenwatch

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

var t0 = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

func testConfig() Config {
	return Config{
		Interval:      20 * time.Second,
		Hold:          60 * time.Second,
		PromptHold:    10 * time.Minute,
		StalledHold:   10 * time.Minute,
		ClearAfter:    2,
		ReminderFirst: 15 * time.Minute,
		ReminderEvery: time.Hour,
		MaxReminders:  4,
		Grace:         60 * time.Second,
		MaxMisses:     3,
		ClientActive:  2 * time.Minute,
	}
}

func abnormal(seat string, now time.Time) Sample {
	return Sample{Seat: seat, At: now, Readable: true, Class: screen.Abnormal, StartedAt: t0.Add(-time.Hour)}
}

func normal(seat string, now time.Time) Sample {
	return Sample{Seat: seat, At: now, Readable: true, Class: screen.Normal, StartedAt: t0.Add(-time.Hour)}
}

func kinds(events []Event) []EventKind {
	var out []EventKind
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func TestAnAbnormalScreenRaisesOnceAfterTheHold(t *testing.T) {
	m := NewMachine(testConfig())
	for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second} {
		if ev := m.Observe(abnormal("seat-a", at(d))); len(ev) != 0 {
			t.Fatalf("at %v: %v, want nothing before the hold", d, ev)
		}
	}
	ev := m.Observe(abnormal("seat-a", at(60*time.Second)))
	if len(ev) != 1 || ev[0].Kind != Raise || ev[0].Cause != CauseAbnormal || ev[0].Seat != "seat-a" {
		t.Fatalf("at the hold: %+v, want one Raise of cause abnormal", ev)
	}
	if ev := m.Observe(abnormal("seat-a", at(80*time.Second))); len(ev) != 0 {
		t.Fatalf("a held screen raised again: %+v", ev)
	}
}

func TestANormalSampleBeforeTheRaiseRestartsTheHold(t *testing.T) {
	m := NewMachine(testConfig())
	m.Observe(abnormal("s", at(0)))
	m.Observe(abnormal("s", at(20*time.Second)))
	m.Observe(normal("s", at(40*time.Second)))
	for _, d := range []int{60, 80, 100} {
		if ev := m.Observe(abnormal("s", at(time.Duration(d)*time.Second))); len(ev) != 0 {
			t.Fatalf("at %vs: %+v, want nothing: the hold restarted at 60s", d, ev)
		}
	}
	if ev := m.Observe(abnormal("s", at(120*time.Second))); len(ev) != 1 || ev[0].Kind != Raise {
		t.Fatalf("at 120s: %+v, want the Raise", ev)
	}
}

func TestARaisedEpisodeClearsOnlyAfterTwoNormalSamples(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		m.Observe(abnormal("s", at(d)))
	}
	if ev := m.Observe(normal("s", at(80*time.Second))); len(ev) != 0 {
		t.Fatalf("one normal sample cleared: %+v", ev)
	}
	if ev := m.Observe(abnormal("s", at(100*time.Second))); len(ev) != 0 {
		t.Fatalf("a flap re-raised: %+v", ev)
	}
	m.Observe(normal("s", at(120*time.Second)))
	ev := m.Observe(normal("s", at(140*time.Second)))
	if got := kinds(ev); len(got) != 1 || got[0] != Clear {
		t.Fatalf("two normal samples: %v, want one Clear", got)
	}
}

func TestRemindersCome_At15MinutesThenHourlyUpToFour(t *testing.T) {
	m := NewMachine(testConfig())
	var raised time.Time
	var got []time.Duration
	for d := time.Duration(0); d <= 6*time.Hour; d += 20 * time.Second {
		for _, e := range m.Observe(abnormal("s", at(d))) {
			switch e.Kind {
			case Raise:
				raised = at(d)
			case Remind:
				got = append(got, at(d).Sub(raised))
			case Clear:
				t.Fatalf("unexpected Clear at %v", d)
			}
		}
	}
	want := []time.Duration{15 * time.Minute, 75 * time.Minute, 135 * time.Minute, 195 * time.Minute}
	if len(got) != len(want) {
		t.Fatalf("reminders at %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reminder %d at %v, want %v", i, got[i], want[i])
		}
	}
}

func TestAnIdleReadyScreenNeverRaises(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= 6*time.Hour; d += 20 * time.Second {
		if ev := m.Observe(normal("s", at(d))); len(ev) != 0 {
			t.Fatalf("at %v: %+v, an unchanging Ready screen is a normal one", d, ev)
		}
	}
}

func busy(seat string, now time.Time, line string) Sample {
	s := normal(seat, now)
	s.Busy, s.BusyLine = true, line
	return s
}

func TestABusyScreenThatAdvancesStaysQuietAndOneThatStallsRaises(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= time.Hour; d += 5 * time.Minute {
		if ev := m.Observe(busy("s", at(d), "✻ Working… ("+d.String()+")")); len(ev) != 0 {
			t.Fatalf("an advancing spinner at %v: %+v", d, ev)
		}
	}
	m = NewMachine(testConfig())
	var raise *Event
	for d := time.Duration(0); d <= 30*time.Minute; d += 20 * time.Second {
		for _, e := range m.Observe(busy("s", at(d), "✻ Working… (12s)")) {
			if e.Kind == Raise && raise == nil {
				e := e
				raise = &e
			}
		}
	}
	if raise == nil || raise.Cause != CauseStalled || raise.Since != t0 {
		t.Fatalf("a frozen spinner: %+v, want a Raise of cause stalled held since the start", raise)
	}
}

func TestAStalledWindowIsLongerThanTheAbnormalHold(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d < 10*time.Minute; d += 20 * time.Second {
		if ev := m.Observe(busy("s", at(d), "✻ Working… (12s)")); len(ev) != 0 {
			t.Fatalf("at %v: %+v, a frozen line is not raised before its own window", d, ev)
		}
	}
}

func TestAClientActiveInTheLastTwoMinutesSuppressesAndAnIdleOneDoesNot(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= 5*time.Minute; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.ClientActiveAt = at(d).Add(-30 * time.Second)
		if ev := m.Observe(s); len(ev) != 0 {
			t.Fatalf("at %v: %+v, an active client means a person is there", d, ev)
		}
	}
	m = NewMachine(testConfig())
	var raised bool
	for d := time.Duration(0); d <= 5*time.Minute; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.ClientActiveAt = t0.Add(-3 * time.Hour)
		for _, e := range m.Observe(s) {
			raised = raised || e.Kind == Raise
		}
	}
	if !raised {
		t.Fatal("an attached but idle client hid the seat, the case the detector is for")
	}
}

func TestTheHoldRestartsWhenAClientGoesIdle(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= 5*time.Minute; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.ClientActiveAt = at(d).Add(-10 * time.Second)
		m.Observe(s)
	}
	if ev := m.Observe(abnormal("s", at(5*time.Minute+20*time.Second))); len(ev) != 0 {
		t.Fatalf("raised the moment the client left: %+v, the hold restarts", ev)
	}
}

func TestAYoungSessionIsNotRaisedWhileItStarts(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= 40*time.Second; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.StartedAt = at(d).Add(-10 * time.Second)
		if ev := m.Observe(s); len(ev) != 0 {
			t.Fatalf("at %v: %+v, the pane is still starting", d, ev)
		}
	}
}

func TestAnEndedPaneIsNeverRaisedAsStuck(t *testing.T) {
	m := NewMachine(testConfig())
	for d := time.Duration(0); d <= time.Hour; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.Class = screen.Ended
		if ev := m.Observe(s); len(ev) != 0 {
			t.Fatalf("at %v: %+v", d, ev)
		}
	}
}

func TestALauncherPromptWaitsItsOwnLongerHold(t *testing.T) {
	m := NewMachine(testConfig())
	var raised time.Duration
	for d := time.Duration(0); d <= 20*time.Minute; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.Class = screen.LauncherPrompt
		for _, e := range m.Observe(s) {
			if e.Kind == Raise && raised == 0 {
				raised = d
				if e.Cause != CausePrompt {
					t.Fatalf("cause %q, want %q", e.Cause, CausePrompt)
				}
			}
		}
	}
	if raised != 10*time.Minute {
		t.Fatalf("raised at %v, want 10m", raised)
	}
}

func TestAUsageLimitScreenRaisesWithItsOwnCause(t *testing.T) {
	m := NewMachine(testConfig())
	var cause Cause
	for d := time.Duration(0); d <= 2*time.Minute; d += 20 * time.Second {
		s := abnormal("s", at(d))
		s.Class = screen.UsageLimit
		for _, e := range m.Observe(s) {
			if e.Kind == Raise {
				cause = e.Cause
			}
		}
	}
	if cause != CauseUsageLimit {
		t.Fatalf("cause %q, want %q", cause, CauseUsageLimit)
	}
}

func TestAPaneThatCannotBeReadCountsAsAMissAndRaisesAfterThree(t *testing.T) {
	m := NewMachine(testConfig())
	unreadable := func(d time.Duration) Sample {
		return Sample{Seat: "s", At: at(d), Readable: false, StartedAt: t0.Add(-time.Hour)}
	}
	if ev := m.Observe(unreadable(0)); len(ev) != 0 {
		t.Fatalf("one miss raised: %+v", ev)
	}
	if ev := m.Observe(unreadable(20 * time.Second)); len(ev) != 0 {
		t.Fatalf("two misses raised: %+v", ev)
	}
	ev := m.Observe(unreadable(40 * time.Second))
	if len(ev) != 1 || ev[0].Kind != Raise || ev[0].Cause != CauseUnreadable {
		t.Fatalf("three misses: %+v, want a Raise of cause unreadable", ev)
	}
}
