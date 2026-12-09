package sessions

import (
	"context"
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// glancingFake is a wind-down that can also look at a session's screen without typing into it:
// the state each named session shows (idle when not set) and the ones whose look fails.
type glancingFake struct {
	windingFake
	looks   map[string]screen.State
	failing map[string]error
	glances int
}

func (f *glancingFake) Glance(_ context.Context, names []string) []sessclose.Glimpse {
	f.glances++
	out := make([]sessclose.Glimpse, len(names))
	for i, n := range names {
		g := sessclose.Glimpse{Name: n, State: screen.Ready}
		if s, ok := f.looks[n]; ok {
			g.State = s
		}
		g.Err = f.failing[n]
		out[i] = g
	}
	return out
}

// glanceRig is windRig with the glancing fake in the wind-down's place.
func glanceRig(t *testing.T, recorded ...string) (*harness, *glancingFake) {
	t.Helper()
	h, inner := windRig(t, recorded...)
	fake := &glancingFake{windingFake: *inner, looks: map[string]screen.State{}, failing: map[string]error{}}
	fake.answers = inner.answers
	h.app.WindDown = fake
	return h, fake
}

// --dry-run says what each live session would get and types into none: no compaction is asked
// for, no key is sent, and the exit is 0.
func TestWindDownDryRunSaysWhatEachSessionWouldGet(t *testing.T) {
	h, fake := glanceRig(t, "ccy-a", "ccy-b", "ccy-d", "ccy-e")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/a", "ccy-c 0 /srv/c", "ccy-d 0 /srv/a", "ccy-e 0 /srv/a")
	fake.looks["ccy-b"] = screen.Busy
	fake.looks["ccy-d"] = screen.Typed
	fake.looks["ccy-e"] = screen.NotDrawn
	exitCodeIs(t, h.run("wind-down", "--dry-run"), term.ExitOK, h)
	want := "ccy-a WOULD-COMPACT\n" +
		"ccy-b WOULD-WAIT-FOR-TURN its turn is running; it is compacted when the turn ends\n" +
		"ccy-c SKIPPED no session record, so no restore brings it back\n" +
		"ccy-d WOULD-LEAVE unsent text is in its box, which is never typed over\n" +
		"ccy-e WOULD-WAIT its prompt is not drawn yet\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q", h.stdout())
	}
	if fake.calls != 0 || h.count("tmux -L ccy send-keys") != 0 || h.count("tmux -L ccy kill-session") != 0 {
		t.Fatalf("a dry run acted: compactions %d, ran %v", fake.calls, h.ran())
	}
	contains(t, "said", h.stderr(), "Dry run")
}

// --idle-only leaves a session in a turn out, at no wait, and compacts the others.
func TestWindDownIdleOnlyLeavesABusySessionOut(t *testing.T) {
	h, fake := glanceRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/a")
	fake.looks["ccy-b"] = screen.Busy
	exitCodeIs(t, h.run("wind-down", "--idle-only"), term.ExitOK, h)
	if len(fake.asked) != 1 || fake.asked[0] != "ccy-a" {
		t.Fatalf("asked %v", fake.asked)
	}
	want := "ccy-a COMPACTED\nccy-b SKIPPED busy: its turn is running, and --idle-only leaves it out\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// A dry run with --idle-only says a busy session would be left out, not waited for.
func TestWindDownDryRunWithIdleOnlyNamesTheSkip(t *testing.T) {
	h, fake := glanceRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/a")
	fake.looks["ccy-b"] = screen.Busy
	exitCodeIs(t, h.run("wind-down", "--dry-run", "--idle-only"), term.ExitOK, h)
	want := "ccy-a WOULD-COMPACT\nccy-b WOULD-SKIP busy: its turn is running, and --idle-only leaves it out\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q", h.stdout())
	}
	if fake.calls != 0 {
		t.Fatalf("compactions %d", fake.calls)
	}
}

// A session whose screen cannot be read is a failure in both modes, and nothing is typed into it:
// guessing it idle could compact over a turn.
func TestWindDownNamesASessionItCouldNotLookAt(t *testing.T) {
	for _, flag := range []string{"--dry-run", "--idle-only"} {
		h, fake := glanceRig(t, "ccy-a", "ccy-b")
		h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/a")
		fake.failing["ccy-b"] = errors.New("the pane could not be captured")
		exitCodeIs(t, h.run("wind-down", flag), term.ExitFailure, h)
		contains(t, flag, h.stdout(), "ccy-b FAILED could not look at its screen: the pane could not be captured")
		for _, asked := range fake.asked {
			if asked == "ccy-b" {
				t.Fatalf("%s compacted ccy-b", flag)
			}
		}
	}
}

// Without either flag nothing is looked at first: the wind-down is what it was.
func TestWindDownWithoutFlagsDoesNotGlance(t *testing.T) {
	h, fake := glanceRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	exitCodeIs(t, h.run("wind-down"), term.ExitOK, h)
	if fake.glances != 0 || len(fake.asked) != 1 {
		t.Fatalf("glances %d, asked %v", fake.glances, fake.asked)
	}
}
