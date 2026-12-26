// Package testbound holds the one bound test code waits under.
package testbound

import "time"

// Wait ends a test that hangs. It is no measure of how long anything takes: a bound a loaded
// host can reach fails a test whose code is sound (project_test_deadline holds tests to it).
const Wait = 5 * time.Minute

// Polling is a poll loop's condition: true until Wait has passed since the call. It reads the
// wall clock here, so that no test does.
func Polling() func() bool {
	end := time.Now().Add(Wait)

	return func() bool { return time.Now().Before(end) }
}
