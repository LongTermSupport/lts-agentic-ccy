package testbound_test

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// A poll that has only just begun has time left.
func TestPollingHoldsAtItsStart(t *testing.T) {
	t.Parallel()
	if polling := testbound.Polling(); !polling() || !polling() {
		t.Fatal("a new poll has no time left")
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
