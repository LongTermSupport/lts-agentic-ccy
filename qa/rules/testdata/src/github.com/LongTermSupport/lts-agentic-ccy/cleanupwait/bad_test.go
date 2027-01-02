package cleanupwait

import (
	"context"
	"os/exec"
	"testing"
)

type running struct{ cmd *exec.Cmd }

func direct(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "child")
	t.Cleanup(func() {
		_ = cmd.Wait() // want `waits on a command bound to the test's context`
	})
}

func derived(tb testing.TB) {
	ctx, cancel := context.WithCancel(tb.Context())
	cmd := exec.CommandContext(ctx, "child")
	tb.Cleanup(func() {
		cancel()
		if err := cmd.Wait(); err != nil { // want `waits on a command bound to the test's context`
			tb.Log(err)
		}
	})
}

func throughAField(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "child")
	r := &running{cmd: cmd}
	t.Cleanup(func() {
		done := make(chan error, 1)
		go func() { done <- r.cmd.Wait() }() // want `waits on a command bound to the test's context`
		<-done
	})
}

func detached(t *testing.T) {
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "child")
	t.Cleanup(func() {
		_ = cmd.Wait()
	})
}

func waitedInTheTest(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "child")
	_ = cmd.Wait()
}
