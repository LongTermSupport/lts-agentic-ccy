package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch/cli"
)

type seats struct {
	list []screenwatch.Seat
	err  error
}

func (s seats) Seats(context.Context) ([]screenwatch.Seat, error) { return s.list, s.err }

type screens struct{ pane string }

func (s screens) Capture(context.Context, string) (string, error) { return s.pane, nil }

func (s screens) ClientActive(context.Context, string) (time.Time, error) { return time.Time{}, nil }

type bus struct{ got []screenwatch.Notice }

func (b *bus) Notify(_ context.Context, n screenwatch.Notice) error {
	b.got = append(b.got, n)
	return nil
}

type feed struct{ polls int }

func (f *feed) Poll(context.Context, time.Time) (screenwatch.Polled, error) {
	f.polls++
	return screenwatch.Polled{}, nil
}

type rig struct {
	deps    cli.Deps
	state   string
	out     *bytes.Buffer
	errs    *bytes.Buffer
	bus     *bus
	feed    *feed
	feedFor []string
	sleeps  int
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{state: t.TempDir(), out: &bytes.Buffer{}, errs: &bytes.Buffer{}, bus: &bus{}, feed: &feed{}}
	r.deps = cli.Deps{
		Getenv: func(k string) string {
			if k == "XDG_STATE_HOME" {
				return r.state
			}
			return ""
		},
		Seats:   seats{list: []screenwatch.Seat{{Name: "seat-a@team-a", Session: "seat-a", Team: "team-a", ID: "worker.7+host.podman", StartedAt: time.Now().Add(-time.Hour)}}},
		Screens: screens{pane: "● done\n\n" + strings.Repeat("─", 30) + "\n❯ \n" + strings.Repeat("─", 30) + "\n  ? for shortcuts\n"},
		Bus:     r.bus,
		Failures: func(team string) screenwatch.FailureSource {
			r.feedFor = append(r.feedFor, team)
			return r.feed
		},
		Now: time.Now,
		Sleep: func(ctx context.Context, _ time.Duration) error {
			r.sleeps++
			if r.sleeps >= 3 {
				return context.Canceled
			}
			return ctx.Err()
		},
		Stdout: r.out,
		Stderr: r.errs,
	}
	return r
}

func TestOnceRunsOneCycleAndLeavesTheHeartbeatAndTheState(t *testing.T) {
	r := newRig(t)
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
	for _, name := range []string{"heartbeat", "state.json"} {
		if _, err := os.Stat(filepath.Join(r.state, "ccy", "screenwatch", name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
	if len(r.feedFor) != 0 {
		t.Fatalf("the feed was built with no switch: %v", r.feedFor)
	}
}

func TestTheLoopRunsEachCycleThenStopsCleanlyWhenTheWaitIsCancelled(t *testing.T) {
	r := newRig(t)
	if code := cli.Main(context.Background(), r.deps, nil); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
	if r.sleeps != 3 {
		t.Fatalf("%d waits, want 3: a cycle then a wait, until cancelled", r.sleeps)
	}
}

func TestTheFeedIsBuiltForEachTeamOfTheSeatsOnlyWhenAskedFor(t *testing.T) {
	r := newRig(t)
	if code := cli.Main(context.Background(), r.deps, []string{"--once", "--feed"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
	if len(r.feedFor) != 1 || r.feedFor[0] != "team-a" || r.feed.polls != 1 {
		t.Fatalf("feed built for %v, polled %d times", r.feedFor, r.feed.polls)
	}
}

func TestACycleThatFailsIsSaidAndExitsOneUnderOnce(t *testing.T) {
	r := newRig(t)
	r.deps.Seats = seats{err: errors.New("no tmux server")}
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 1 || !strings.Contains(r.errs.String(), "no tmux server") {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
}

func TestACycleThatFailsInTheLoopIsSaidAndTheLoopGoesOn(t *testing.T) {
	r := newRig(t)
	r.deps.Seats = seats{err: errors.New("no tmux server")}
	if code := cli.Main(context.Background(), r.deps, nil); code != 0 || r.sleeps != 3 || strings.Count(r.errs.String(), "no tmux server") != 3 {
		t.Fatalf("exit %d, %d waits, stderr %q: each failed cycle is said, and the next one tried", code, r.sleeps, r.errs.String())
	}
}

func TestAnUnknownFlagIsAUsageError(t *testing.T) {
	r := newRig(t)
	if code := cli.Main(context.Background(), r.deps, []string{"--nope"}); code != 64 {
		t.Fatalf("exit %d, want 64", code)
	}
}

func TestNoStateHomeIsAnEnvironmentError(t *testing.T) {
	r := newRig(t)
	r.deps.Getenv = func(string) string { return "" }
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 78 || r.errs.Len() == 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
}

func TestTheStateHomeFallsBackToHomeAndMustBeAbsolute(t *testing.T) {
	r := newRig(t)
	home := t.TempDir()
	r.deps.Getenv = func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "ccy", "screenwatch", "heartbeat")); err != nil {
		t.Fatal(err)
	}
	r.deps.Getenv = func(k string) string {
		if k == "XDG_STATE_HOME" {
			return "relative/state"
		}
		return ""
	}
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 78 {
		t.Fatalf("a relative state home: exit %d", code)
	}
}

func TestAWaitThatFailsForAnyOtherReasonStopsTheLoop(t *testing.T) {
	r := newRig(t)
	r.deps.Sleep = func(context.Context, time.Duration) error { return errors.New("timer broke") }
	if code := cli.Main(context.Background(), r.deps, nil); code != 1 || !strings.Contains(r.errs.String(), "timer broke") {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
}

func TestAStateFileThatCannotBeReadStopsTheStart(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.state, "ccy", "screenwatch")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 78 || !strings.Contains(r.errs.String(), "state") {
		t.Fatalf("exit %d, stderr %q: 78 is the one the unit does not restart", code, r.errs.String())
	}

	if r.sleeps != 0 {
		t.Fatalf("%d waits: a state that is not JSON will not mend on a retry", r.sleeps)
	}

	if len(r.bus.got) != 1 || r.bus.got[0].Kind != screenwatch.NoticeDetectorDown || r.bus.got[0].Team != "team-a" {
		t.Fatalf("notices %+v, want one detector-down to the team the seats sit on", r.bus.got)
	}

	text := r.bus.got[0].Text()
	if !strings.Contains(text, "not running") || strings.Contains(text, r.state) {
		t.Fatalf("notice %q: it says the detector is down, with no path of this host", text)
	}
}

func TestAStateReadThatFailsIsTriedThreeTimesThenTheUnitRestartsIt(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.state, "ccy", "screenwatch", "state.json")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	if code := cli.Main(context.Background(), r.deps, []string{"--once"}); code != 1 {
		t.Fatalf("exit %d, stderr %q: a read that failed exits 1, which the unit restarts", code, r.errs.String())
	}

	if r.sleeps != 2 || len(r.bus.got) != 0 {
		t.Fatalf("%d waits and notices %+v, want 3 tries (2 waits) and no notice: it may be a blip", r.sleeps, r.bus.got)
	}
}

func TestACycleCutShortByTheStopIsNotSaidAsAFailure(t *testing.T) {
	r := newRig(t)
	r.deps.Seats = seats{err: errors.New("no tmux server")}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if code := cli.Main(ctx, r.deps, []string{"--once"}); code != 0 || r.errs.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.errs.String())
	}
}
