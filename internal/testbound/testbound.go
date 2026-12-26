// Package testbound holds the bounds test code waits under: one for a build, one for the rest.
package testbound

import "time"

// Wait ends a test that hangs. It is no measure of how long anything takes: a bound a loaded
// host can reach fails a test whose code is sound (project_test_deadline holds tests to it).
const Wait = 5 * time.Minute

// Build ends a hung wait on a build, the slowest step a test has and the one load slows most.
const Build = 10 * time.Minute

// Polling is a poll loop's condition: true until Wait has passed since the call. It reads the
// wall clock here, so that no test does.
func Polling() func() bool { return polling(time.Now) }

func polling(now func() time.Time) func() bool {
	end := now().Add(Wait)

	return func() bool { return now().Before(end) }
}
