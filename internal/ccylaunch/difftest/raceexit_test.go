package difftest

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// quietExit is the race runtime's option that lets a program exit at once. Without it a race build
// sleeps a second before every exit, and each scenario starts the stand-in many times.
const quietExit = "atexit_sleep_ms=0"

// raceExitFault is why a stand-in must not run: a race build whose GORACE leaves the exit sleep on.
func raceExitFault(race bool, gorace string) error {
	// Any other value of the option is a fault wherever it stands, so no reading order is assumed.
	fields := strings.Fields(gorace)
	other := slices.ContainsFunc(fields, func(f string) bool {
		return strings.HasPrefix(f, "atexit_sleep_ms=") && f != quietExit
	})
	if !race || (slices.Contains(fields, quietExit) && !other) {
		return nil
	}
	return errors.New("a race build started without GORACE=" + quietExit + " sleeps before it exits")
}

func TestARaceStandInNeedsTheExitSleepOff(t *testing.T) {
	for _, c := range []struct {
		race   bool
		gorace string
		fault  bool
	}{
		{race: true, gorace: "", fault: true},
		{race: true, gorace: "atexit_sleep_ms=10", fault: true},
		{race: true, gorace: "halt_on_error=1 " + quietExit, fault: false},
		{race: true, gorace: quietExit + " atexit_sleep_ms=5", fault: true},
		{race: true, gorace: "atexit_sleep_ms=5 " + quietExit, fault: true},
		{race: false, gorace: "", fault: false},
	} {
		if got := raceExitFault(c.race, c.gorace); (got != nil) != c.fault {
			t.Errorf("race %v, GORACE %q: got %v, fault wanted %v", c.race, c.gorace, got, c.fault)
		}
	}
}
