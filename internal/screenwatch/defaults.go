package screenwatch

import (
	"context"
	"time"
)

// DefaultConfig is the machine's timings as the plan fixes them: a sample every 20 s, three over
// 60 s to raise, two normal samples to clear, a reminder at 15 min then hourly (four at most).
func DefaultConfig() Config {
	return Config{
		Interval:      20 * time.Second,
		Hold:          60 * time.Second,
		PromptHold:    10 * time.Minute,
		StalledHold:   10 * time.Minute,
		TypedHold:     15 * time.Minute,
		ClearAfter:    2,
		ReminderFirst: 15 * time.Minute,
		ReminderEvery: time.Hour,
		MaxReminders:  4,
		Grace:         60 * time.Second,
		MaxMisses:     3,
		ClientActive:  2 * time.Minute,
	}
}

// DefaultRouteConfig is the router's limits: six notices an hour to one coordinator, then a digest;
// more than three seats raising inside five minutes is a classifier that no longer fits, held for
// 30 minutes and alerted hourly.
func DefaultRouteConfig() RouteConfig {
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

// FleetFlipOnly is a Versions with no golden version to compare the installed Claude Code with:
// it never says there is a mismatch, so the fleet flip (several seats leaving the normal screens
// at once) is the only sign of one.
type FleetFlipOnly struct{}

// Version is the zero Version: no mismatch known.
func (FleetFlipOnly) Version(context.Context) Version { return Version{} }
