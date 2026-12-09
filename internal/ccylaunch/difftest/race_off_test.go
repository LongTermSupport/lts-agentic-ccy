//go:build !race

package difftest

// raceEnabled is whether this test run has the race detector, which the helper then has too.
const raceEnabled = false
