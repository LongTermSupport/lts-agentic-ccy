package restartvm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

var (
	guestA = Guest{Name: "guest-a", Method: ReachLXCAttach, Target: "worker"}
	guestB = Guest{Name: "guest-b", Method: ReachSSH, Target: "worker@guest-b"}
)

const (
	windA   = "lxc-attach -n guest-a -- runuser -u worker -- ccy-sessions wind-down --wait 90"
	dryA    = "lxc-attach -n guest-a -- runuser -u worker -- ccy-sessions wind-down --dry-run"
	verifyA = "lxc-attach -n guest-a -- runuser -u worker -- ccy-sessions verify --wait 30"
	windB   = "ssh -T -o BatchMode=yes worker@guest-b -- ccy-sessions wind-down --wait 90"
)

func newContract(f *execx.Fake) Contract {
	return Contract{Run: f, Guests: []Guest{guestA, guestB}, Command: "ccy-sessions", Wait: 90 * time.Second, VerifyWait: 30 * time.Second}
}

func on(f *execx.Fake, line string, r execx.Result) {
	f.On(strings.Fields(line), r)
}

func TestSplitSeparatesTheDeclaredGuestsFromEveryOtherSessionKeepingOrder(t *testing.T) {
	c := newContract(&execx.Fake{})

	guests, others := c.Split([]string{"ccy-a", "guest-b", "ccy-b", "guest-a"})

	if strings.Join(guests, ",") != "guest-b,guest-a" || strings.Join(others, ",") != "ccy-a,ccy-b" {
		t.Fatalf("guests %v, others %v", guests, others)
	}
}

func TestAGuestThatWindsDownWithExitZeroIsCompacted(t *testing.T) {
	f := &execx.Fake{}
	on(f, windA, execx.Result{})

	got := newContract(f).CompactAll(context.Background(), []string{"guest-a"})

	if len(got) != 1 || got[0].Session != "guest-a" || !got[0].Compacted {
		t.Fatalf("got %+v", got)
	}
}

func TestAGuestThatDidNotFinishIsNotCompactedAndSaysWhyInItsOwnWords(t *testing.T) {
	f := &execx.Fake{}
	on(f, windA, execx.Result{ExitCode: 1, Stderr: []byte("session s-1 still busy\nmore detail\n")})

	got := newContract(f).CompactAll(context.Background(), []string{"guest-a"})

	if got[0].Compacted || !strings.Contains(got[0].Reason, "session s-1 still busy") {
		t.Fatalf("got %+v", got)
	}
}

func TestAGuestThatCannotBeReachedOrHasNoContractIsNotCompacted(t *testing.T) {
	cases := map[string]execx.Result{
		"a usage refusal (exit 2)":       {ExitCode: 2, Stderr: []byte("usage: unknown verb\n")},
		"a command not found (exit 127)": {ExitCode: 127, Stderr: []byte("ccy-sessions: not found\n")},
		"a killed connection (exit 255)": {ExitCode: 255, Stderr: []byte("connection refused\n")},
	}
	for name, res := range cases {
		f := &execx.Fake{}
		on(f, windA, res)

		got := newContract(f).CompactAll(context.Background(), []string{"guest-a"})

		if got[0].Compacted || got[0].Reason == "" {
			t.Errorf("%s: %+v: only exit 0 is compacted, and the reason is never empty", name, got)
		}
	}
}

func TestAReachThatCannotStartIsNotCompactedAndNamesTheFault(t *testing.T) {
	f := &execx.Fake{} // no rule: the command cannot be started

	got := newContract(f).CompactAll(context.Background(), []string{"guest-a"})

	if got[0].Compacted || !strings.Contains(got[0].Reason, "guest-a") {
		t.Fatalf("got %+v", got)
	}
}

func TestGuestsAreWoundDownOneAtATimeInTheOrderGiven(t *testing.T) {
	f := &execx.Fake{}
	on(f, windA, execx.Result{})
	on(f, windB, execx.Result{})

	got := newContract(f).CompactAll(context.Background(), []string{"guest-b", "guest-a"})

	calls := f.Calls()
	if len(got) != 2 || got[0].Session != "guest-b" || got[1].Session != "guest-a" || len(calls) != 2 || calls[0].Name != "ssh" {
		t.Fatalf("results %+v, calls %v", got, calls)
	}
}

func TestAnUndeclaredGuestIsNeverReachedAndIsNotCompacted(t *testing.T) {
	f := &execx.Fake{}

	got := newContract(f).CompactAll(context.Background(), []string{"guest-z"})

	if got[0].Compacted || !strings.Contains(got[0].Reason, "not declared") || len(f.Calls()) != 0 {
		t.Fatalf("got %+v, calls %v", got, f.Calls())
	}
}

func TestTheProbeAsksTheGuestWhatItWouldDoAndChangesNothing(t *testing.T) {
	f := &execx.Fake{}
	on(f, dryA, execx.Result{})

	got := newContract(f).Probe(context.Background(), guestA)

	want := Session{ID: "guest-a", Kind: LXC, Screen: ScreenReady, Record: RecordOK}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAGuestWhoseDryRunRefusesIsABlockerInTheGuestsOwnWords(t *testing.T) {
	f := &execx.Fake{}
	on(f, dryA, execx.Result{ExitCode: 1, Stderr: []byte("no record for s-1\n")})

	got := newContract(f).Probe(context.Background(), guestA)

	if !strings.Contains(got.RestoreRefusal, "no record for s-1") {
		t.Fatalf("got %+v", got)
	}
}

func TestAGuestWithNoContractIsABlockerNotASilentPass(t *testing.T) {
	f := &execx.Fake{}
	on(f, dryA, execx.Result{ExitCode: 127, Stderr: []byte("ccy-sessions: not found\n")})

	got := newContract(f).Probe(context.Background(), guestA)

	if got.RestoreRefusal == "" {
		t.Fatalf("got %+v: a guest that does not answer the contract must block the run", got)
	}
}

func TestVerifyReadsOnlyTheExitCodeAndOKAndDEADLines(t *testing.T) {
	f := &execx.Fake{}
	on(f, verifyA, execx.Result{Stdout: []byte("some banner we do not parse\nOK seat-1\nOK seat-2\n")})

	got := newContract(f).Verify(context.Background(), []string{"guest-a"})

	if len(got) != 1 || got[0].Session != "guest-a" || !got[0].OK {
		t.Fatalf("got %+v", got)
	}
}

func TestVerifyFailsAGuestWithADeadSeatEvenWhenItExitsZero(t *testing.T) {
	f := &execx.Fake{}
	on(f, verifyA, execx.Result{Stdout: []byte("OK seat-1\nDEAD seat-2\n")})

	got := newContract(f).Verify(context.Background(), []string{"guest-a"})

	if got[0].OK || !strings.Contains(got[0].Reason, "seat-2") {
		t.Fatalf("got %+v", got)
	}
}

func TestVerifyFailsOnANonZeroExitAndOnAnUnreachableGuest(t *testing.T) {
	f := &execx.Fake{}
	on(f, verifyA, execx.Result{ExitCode: 1, Stdout: []byte("OK seat-1\n")})

	got := newContract(f).Verify(context.Background(), []string{"guest-a", "guest-b"})

	if len(got) != 2 || got[0].OK || got[1].OK {
		t.Fatalf("got %+v: an exit that is not 0 and a guest that cannot be reached both fail", got)
	}
}

func TestVerifyOfAnUndeclaredGuestFailsWithoutReachingAnything(t *testing.T) {
	f := &execx.Fake{}

	got := newContract(f).Verify(context.Background(), []string{"guest-z"})

	if got[0].OK || !strings.Contains(got[0].Reason, "not declared") || len(f.Calls()) != 0 {
		t.Fatalf("got %+v, calls %v", got, f.Calls())
	}
}

func TestVerifyOfAGuestThatSaidNothingAtAllFails(t *testing.T) {
	f := &execx.Fake{}
	on(f, verifyA, execx.Result{})

	got := newContract(f).Verify(context.Background(), []string{"guest-a"})

	if got[0].OK {
		t.Fatalf("got %+v: a guest that names no seat has verified nothing", got)
	}
}

func TestAContextThatEndedStopsTheGuestsStillToBeAsked(t *testing.T) {
	f := &execx.Fake{}
	on(f, windA, execx.Result{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := newContract(f).CompactAll(ctx, []string{"guest-a"})

	if got[0].Compacted || !errors.Is(ctx.Err(), context.Canceled) || len(f.Calls()) != 0 {
		t.Fatalf("got %+v, calls %v", got, f.Calls())
	}
}
