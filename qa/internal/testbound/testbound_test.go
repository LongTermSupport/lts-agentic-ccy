package testbound_test

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/testbound"
)

// The bound outlasts a loaded host and still ends a hung test well inside the gate's timeout.
func TestWaitIsMinutesAndUnderTheGateTimeout(t *testing.T) {
	t.Parallel()
	if testbound.Wait < time.Minute || testbound.Wait > 10*time.Minute {
		t.Fatalf("testbound.Wait is %s", testbound.Wait)
	}
}
