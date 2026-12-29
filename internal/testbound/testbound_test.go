package testbound_test

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// A poll holds until Wait has passed since it began, and not at or after that.
func TestPollingEndsOnceWaitHasPassed(t *testing.T) {
	t.Parallel()
	start := time.Unix(0, 0)
	at := start
	polling := testbound.PollingOn(func() time.Time { return at })
	for _, row := range []struct {
		since time.Duration
		holds bool
	}{
		{0, true},
		{testbound.Wait - time.Nanosecond, true},
		{testbound.Wait, false},
		{testbound.Wait + time.Nanosecond, false},
	} {
		at = start.Add(row.since)
		if got := polling(); got != row.holds {
			t.Errorf("%s after its start the poll holds: %t", row.since, got)
		}
	}
}

// A build's bound is longer than any other wait and ends well inside the 60 minutes the gate
// gives a go test run (qa/go-qa.toml, [test] timeout).
func TestBuildIsLongerThanWaitAndInsideTheGateTimeout(t *testing.T) {
	t.Parallel()
	if testbound.Build < 10*time.Minute || testbound.Build <= testbound.Wait || testbound.Build >= time.Hour {
		t.Fatalf("testbound.Build is %s", testbound.Build)
	}
}

// The bound outlasts a loaded host and ends a hung test inside the ten minutes a go test run
// with no -timeout allows, so the test that hung is the one named.
func TestWaitIsMinutesAndUnderTheGateTimeout(t *testing.T) {
	t.Parallel()
	if testbound.Wait < time.Minute || testbound.Wait >= 10*time.Minute {
		t.Fatalf("testbound.Wait is %s", testbound.Wait)
	}
}
