package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type rig struct {
	home  string
	fake  *execx.Fake
	errw  *bytes.Buffer
	env   map[string]string
	ticks chan time.Time
}

// newRig has a 2 MiB npm cache under a home, and every tool installed.
func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{home: t.TempDir(), fake: &execx.Fake{}, errw: &bytes.Buffer{}, env: map[string]string{}, ticks: make(chan time.Time)}
	r.env["HOME"] = r.home
	dir := filepath.Join(r.home, ".npm")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob"), bytes.Repeat([]byte("x"), 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) run(ctx context.Context, args ...string) term.ExitCode {
	look := func(name string) (string, error) {
		if name == "npm" {
			return "/usr/bin/npm", nil
		}
		return "", exec.ErrNotFound
	}
	return run(ctx, args, func(k string) string { return r.env[k] }, r.fake, look, r.ticks, r.errw)
}

func (r *rig) npmEmptiesItsCache() {
	r.fake.OnFunc([]string{"npm"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, os.Remove(filepath.Join(r.home, ".npm", "blob"))
	})
}

func TestOnceOverTheLimitPrunesAndSucceeds(t *testing.T) {
	r := newRig(t)
	r.env["CCY_CACHE_LIMIT_MIB"] = "1"
	r.npmEmptiesItsCache()

	code := r.run(context.Background(), "--once")

	if code != term.ExitOK || !r.fake.Called("npm") {
		t.Fatalf("exit %d, stderr %q, calls %v", code, r.errw, r.fake.Calls())
	}
}

func TestOnceUnderTheDefaultLimitPrunesNothing(t *testing.T) {
	r := newRig(t)

	code := r.run(context.Background(), "--once")

	if code != term.ExitOK || len(r.fake.Calls()) != 0 {
		t.Fatalf("exit %d, calls %v", code, r.fake.Calls())
	}
}

// A cache that will not shrink is said, never a reason to stop the container's start.
func TestOnceThatLeavesTheCachesOverTheLimitSaysSoAndSucceeds(t *testing.T) {
	r := newRig(t)
	r.env["CCY_CACHE_LIMIT_MIB"] = "1"
	r.fake.On([]string{"npm"}, execx.Result{})

	code := r.run(context.Background(), "--once")

	if code != term.ExitOK || !strings.Contains(r.errw.String(), "still over") {
		t.Fatalf("exit %d, stderr %q", code, r.errw)
	}
}

func TestABadLimitStopsTheStartNamingTheSetting(t *testing.T) {
	r := newRig(t)
	r.env["CCY_CACHE_LIMIT_MIB"] = "unlimited"

	code := r.run(context.Background(), "--once")

	if code != term.ExitFailure || !strings.Contains(r.errw.String(), "CCY_CACHE_LIMIT_MIB") || len(r.fake.Calls()) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %v", code, r.errw, r.fake.Calls())
	}
}

func TestNoHomeIsAFailureNotAGuess(t *testing.T) {
	r := newRig(t)
	r.env["HOME"] = ""

	code := r.run(context.Background(), "--once")

	if code != term.ExitFailure || !strings.Contains(r.errw.String(), "HOME") {
		t.Fatalf("exit %d, stderr %q", code, r.errw)
	}
}

func TestAnUnknownArgumentIsUsage(t *testing.T) {
	r := newRig(t)

	code := r.run(context.Background(), "--now")

	if code != term.ExitUsage || !strings.Contains(r.errw.String(), "--now") {
		t.Fatalf("exit %d, stderr %q", code, r.errw)
	}
}

// With no argument it watches, and ends cleanly when the session's container stops it.
func TestWatchingEndsCleanlyWhenItsContextEnds(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	code := r.run(ctx)

	if code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.errw)
	}
}
