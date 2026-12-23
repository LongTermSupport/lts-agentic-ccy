package screenwatch

import (
	"context"
	"testing"
	"time"
)

func TestTheDefaultTimingsAreTheOnesThePlanFixes(t *testing.T) {
	c := DefaultConfig()
	if c.Interval != 20*time.Second || c.Hold != 60*time.Second || c.ClearAfter != 2 ||
		c.ReminderFirst != 15*time.Minute || c.ReminderEvery != time.Hour || c.MaxReminders != 4 ||
		c.MaxMisses != 3 || c.ClientActive != 2*time.Minute || c.StalledHold != 10*time.Minute ||
		c.TypedHold != 15*time.Minute {
		t.Fatalf("config %+v", c)
	}
	r := DefaultRouteConfig()
	if r.MismatchHold != 30*time.Minute || r.MismatchRepeat != time.Hour || r.FlipSeats != 3 || r.FlipWindow != 5*time.Minute || r.Ceiling < 1 {
		t.Fatalf("route config %+v", r)
	}
}

func TestWithNoGoldenVersionToCompareTheFleetFlipIsTheOnlyMismatchSign(t *testing.T) {
	if got := (FleetFlipOnly{}).Version(context.Background()); got.Mismatch {
		t.Fatalf("version %+v", got)
	}
}
