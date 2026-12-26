// Package testbound holds the one bound test code waits under.
package testbound

import "time"

// Wait ends a test that hangs. It is no measure of how long anything takes: a bound a loaded
// host can reach fails a test whose code is sound (project_test_deadline holds tests to it).
const Wait = 5 * time.Minute
