package testdeadline

import (
	"context"
	"net"
	"os/exec"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

const patience = 5 * time.Second

func TestLiteralDeadlines(t *testing.T) {
	_, cancel := context.WithTimeout(t.Context(), 5*time.Second) // want `test deadline`
	cancel()
	_, cancel = context.WithTimeoutCause(t.Context(), patience, nil) // want `test deadline`
	cancel()
	_, cancel = context.WithTimeout(t.Context(), testbound.Wait/60) // want `test deadline`
	cancel()
	_, cancel = context.WithDeadline(t.Context(), time.Now().Add(time.Minute)) // want `test deadline`
	cancel()
	<-time.After(time.Second)                  // want `test deadline`
	time.NewTimer(patience).Reset(time.Second) // want `test deadline` `test deadline`
	time.AfterFunc(time.Second, cancel)        // want `test deadline`
	cmd := exec.Command("true")
	cmd.WaitDelay = time.Second       // want `test deadline`
	_ = exec.Cmd{WaitDelay: patience} // want `test deadline`
}

func TestAllowedDeadlines(t *testing.T) {
	_, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	cancel()
	_, cancel = context.WithDeadline(t.Context(), time.Now().Add(testbound.Wait))
	cancel()
	_, cancel = context.WithTimeout(t.Context(), 0)
	cancel()
	_ = time.Now().Add(-time.Hour)
	// A test's own clock is simulated time: nothing waits on it.
	base := time.Unix(0, 0)
	_ = base.Add(20 * time.Second)
}

// The same arithmetic is a deadline once the real clock is held against it.
func TestSimulatedTimeUsedAsADeadline(t *testing.T) {
	base := time.Unix(0, 0)
	_, cancel := context.WithDeadline(t.Context(), base.Add(time.Minute)) // want `test deadline`
	cancel()
	_, cancel = context.WithDeadlineCause(t.Context(), base.Add(time.Minute), nil) // want `test deadline`
	cancel()
	var conn net.Conn
	_ = conn.SetReadDeadline(base.Add(time.Second)) // want `test deadline`
	_ = time.Now().Before(base.Add(time.Second))    // want `test deadline`
	_ = time.Now().After(base.Add(time.Second))     // want `test deadline`
	_ = base.Before(base.Add(time.Second))
	time.Sleep(time.Millisecond)
	computed := time.Duration(len(t.Name())) * time.Second
	<-time.After(computed)
}
