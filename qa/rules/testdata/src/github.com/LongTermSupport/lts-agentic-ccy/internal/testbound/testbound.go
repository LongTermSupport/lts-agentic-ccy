// Package testbound is the fixture's twin of the bound a test waits under.
package testbound

import "time"

// Wait is the bound.
const Wait = 5 * time.Minute

// Build is the bound of a build.
const Build = 10 * time.Minute

// Polling is a poll loop's condition.
func Polling() func() bool { return func() bool { return false } }
