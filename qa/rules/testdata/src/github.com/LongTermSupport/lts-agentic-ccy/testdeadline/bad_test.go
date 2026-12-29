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

// Wait has the bound's name and is not the bound.
const Wait = 5 * time.Second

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
	cmd.WaitDelay = time.Second                        // want `test deadline`
	_ = exec.Cmd{WaitDelay: patience}                  // want `test deadline`
	_, cancel = context.WithTimeout(t.Context(), Wait) // want `test deadline`
	cancel()
	_, cancel = context.WithTimeout(t.Context(), testbound.Wait*2) // want `test deadline`
	cancel()
	_, cancel = context.WithDeadlineCause(t.Context(), time.Now().Add(time.Minute), nil) // want `test deadline`
	cancel()
	// Meant to be flagged though nothing waits on it: a time that is only data comes from a
	// fixed time, so that a test does not turn on when it runs.
	lease := time.Now().Add(time.Hour) // want `test deadline`
	_ = lease
}

func TestAllowedDeadlines(t *testing.T) {
	_, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	cancel()
	_, cancel = context.WithTimeout(t.Context(), testbound.Build)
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

const attempts = 100

// A poll that gives up after a count of pauses is a deadline written as a count.
func TestCountedPolls(t *testing.T) {
	var ready bool
	for range 100 { // want `test deadline`
		if ready {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	for range attempts { // want `test deadline`
		time.Sleep(time.Millisecond)
	}
	for i := 0; i < attempts; i++ { // want `test deadline`
		time.Sleep(time.Millisecond)
	}
	for polling := testbound.Polling(); polling(); {
		time.Sleep(time.Millisecond)
	}
	for range 3 {
		ready = !ready
	}
	for range len(t.Name()) {
		time.Sleep(time.Millisecond)
	}
	for i := 0; i <= 3; i += 1 { // want `test deadline`
		time.Sleep(time.Millisecond)
	}
	// A wait for so many things is no count of pauses: nothing steps towards the number.
	var got []int
	for len(got) < 3 {
		time.Sleep(time.Millisecond)
		got = append(got, 1)
	}
	// Not caught: a count that runs downwards.
	for i := 100; i > 0; i-- {
		time.Sleep(time.Millisecond)
	}
	// Not caught: a pause inside a nested statement.
	for range 100 {
		if !ready {
			time.Sleep(time.Millisecond)
		}
	}
}

// The same arithmetic is a deadline once the real clock is held against it.
func TestSimulatedTimeUsedAsADeadline(t *testing.T) {
	base := time.Unix(0, 0)
	_, cancel := context.WithDeadline(t.Context(), base.Add(time.Minute)) // want `test deadline`
	cancel()
	_, cancel = context.WithDeadlineCause(t.Context(), base.Add(time.Minute), nil) // want `test deadline`
	cancel()
	var conn net.Conn
	_ = conn.SetReadDeadline(base.Add(time.Second))  // want `test deadline`
	_ = conn.SetWriteDeadline(base.Add(time.Second)) // want `test deadline`
	_ = conn.SetDeadline(base.Add(time.Second))      // want `test deadline`
	_ = time.Now().Before(base.Add(time.Second))     // want `test deadline`
	_ = time.Now().After(base.Add(time.Second))      // want `test deadline`
	_ = base.Before(base.Add(time.Second))
	time.Sleep(time.Millisecond)
	computed := time.Duration(len(t.Name())) * time.Second
	<-time.After(computed)
}
