package screenwatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeVersion struct{ v Version }

func (f fakeVersion) Version(context.Context) Version { return f.v }

type fakeStamp struct{ at []time.Time }

func (f *fakeStamp) Stamp(now time.Time) error { f.at = append(f.at, now); return nil }

func newLoop(t *testing.T, scr fakeScreens, bus *fakeBus, stamp *fakeStamp) *Loop {
	t.Helper()
	return NewLoop(Deps{
		Seats:   fakeSeats{seats: []Seat{{Name: "seat-a", Coordinator: "coord", StartedAt: t0.Add(-time.Hour)}}},
		Screens: scr,
		Bus:     bus,
		Version: fakeVersion{},
		Stamp:   stamp,
	}, testConfig(), routeConfig())
}

const dialogPane = "Do you want to proceed?\n❯ 1. Yes\n  2. No\n"

func TestAStuckSeatIsRaisedToItsCoordinatorWithAnExcerptAndStamped(t *testing.T) {
	bus, stamp := &fakeBus{}, &fakeStamp{}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": dialogPane}}, bus, stamp)
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	if len(bus.said) != 1 || bus.said[0].to != "coord" || !strings.HasPrefix(bus.said[0].text, "WARN seat-a: not on a normal screen") {
		t.Fatalf("said %+v", bus.said)
	}
	if !strings.Contains(bus.said[0].text, "screen: abnormal") {
		t.Fatalf("no excerpt in\n%s", bus.said[0].text)
	}
	if len(stamp.at) != 4 {
		t.Fatalf("%d heartbeat stamps, want one per step", len(stamp.at))
	}
}

func TestAFailedDeliveryIsReturnedAndRetriedNotLost(t *testing.T) {
	bus, stamp := &fakeBus{}, &fakeStamp{}
	l := newLoop(t, fakeScreens{panes: map[string]string{"seat-a": dialogPane}}, bus, stamp)
	for d := time.Duration(0); d < 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	bus.failWith = errors.New("bus down")
	err := l.Step(context.Background(), at(60*time.Second))
	if err == nil || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("err %v, want the bus failure returned", err)
	}
	bus.failWith = nil
	if err := l.Step(context.Background(), at(80*time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(bus.said) != 1 {
		t.Fatalf("said %+v, want the raise delivered once after the retry", bus.said)
	}
}

func TestAClearIsDeliveredWhenTheSeatReturnsToANormalScreen(t *testing.T) {
	bus, stamp := &fakeBus{}, &fakeStamp{}
	panes := map[string]string{"seat-a": dialogPane}
	l := newLoop(t, fakeScreens{panes: panes}, bus, stamp)
	for d := time.Duration(0); d <= 60*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	panes["seat-a"] = box("● done")
	for d := 80 * time.Second; d <= 100*time.Second; d += 20 * time.Second {
		if err := l.Step(context.Background(), at(d)); err != nil {
			t.Fatal(err)
		}
	}
	if len(bus.said) != 2 || !strings.HasPrefix(bus.said[1].text, "INFO seat-a: back on a normal screen") {
		t.Fatalf("said %+v", bus.said)
	}
}

func TestAStepFailsWhenTheRegistryCannotBeRead(t *testing.T) {
	l := NewLoop(Deps{
		Seats:   fakeSeats{err: errors.New("registry unreadable")},
		Screens: fakeScreens{}, Bus: &fakeBus{}, Version: fakeVersion{}, Stamp: &fakeStamp{},
	}, testConfig(), routeConfig())
	if err := l.Step(context.Background(), at(0)); err == nil || !strings.Contains(err.Error(), "registry unreadable") {
		t.Fatalf("err %v", err)
	}
}
