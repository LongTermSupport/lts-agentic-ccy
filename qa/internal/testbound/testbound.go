// Package testbound is the QA module's twin of internal/testbound, which this module cannot
// import: the one bound its test code waits under.
package testbound

import "time"

// Wait ends a test that hangs. It is no measure of how long anything takes.
const Wait = 5 * time.Minute

// Build ends a hung wait on a build.
const Build = 10 * time.Minute
