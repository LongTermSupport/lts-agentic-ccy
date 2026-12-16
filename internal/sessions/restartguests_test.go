package sessions

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	guestsRel   = "home/.config/ccy/restart-vm-guests"
	inGuestA    = "lxc-attach -n guest-a -- runuser -u worker -- ccy-sessions "
	guestDryRun = inGuestA + "wind-down --dry-run"
	guestWind   = inGuestA + "wind-down --wait"
	guestVerify = inGuestA + "verify --wait"
)

// guestRig is restartRig for a test that does not look at the container wind-down's fake.
func guestRig(t *testing.T, recorded ...string) *harness {
	t.Helper()
	h, fake := restartRig(t, recorded...)
	h.app.WindDown = fake
	return h
}

// declareGuest writes the operator's declaration of one lxc-attach guest.
func declareGuest(h *harness) {
	h.write(guestsRel, "# the guests a restart reaches\nguest-a lxc-attach worker\n")
}

func guestSays(h *harness, line string, r execx.Result) {
	h.fake.On(strings.Fields(line), r)
}

func TestRestartVMDryRunPlansADeclaredGuestAmongTheSessions(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{})

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Plan for 2 session(s)")
	if h.count("lxc-attach") != 1 {
		t.Fatalf("the guest was asked %d times, want once, ran %v", h.count("lxc-attach"), h.ran())
	}
}

func TestRestartVMDryRunBlocksOnAGuestThatRefusesItsOwnDryRun(t *testing.T) {
	h, fake := restartRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{ExitCode: 1, Stderr: []byte("no record for s-1\n")})

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitFailure, h)

	contains(t, "blocker", h.stdout(), "BLOCKED guest-a", "no record for s-1")
	if fake.calls != 0 || h.count(guestWind) != 0 {
		t.Fatalf("a blocked run wound something down: %v", h.ran())
	}
}

func TestRestartVMNoRebootWindsAGuestDownWithTheContainerSessionsAndKeepsItsKind(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{})
	guestSays(h, guestWind, execx.Result{})

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitOK, h)

	contains(t, "rows", h.stdout(), "ccy-a COMPACTED", "guest-a COMPACTED")
	data, err := rootfs.ReadFile(stateFileOf(t, h))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := restartvm.DecodeState(data)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]restartvm.Kind{}
	for _, r := range rows {
		kinds[r.Session] = r.Kind
	}
	if kinds["guest-a"] != restartvm.LXC || kinds["ccy-a"] != restartvm.Container {
		t.Fatalf("kept kinds %v: the post-boot half needs to know which row is a guest", kinds)
	}
}

func TestRestartVMNoRebootNamesAGuestThatDidNotFinishAndStopsAtTheBarrier(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{})
	guestSays(h, guestWind, execx.Result{ExitCode: 1, Stderr: []byte("seat s-2 still in a turn\n")})

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitFailure, h)

	contains(t, "rows", h.stdout(), "guest-a NOT-COMPACTED", "seat s-2 still in a turn")
	contains(t, "said", h.stderr(), "did not compact")
}

func TestRestartVMBlocksWhenAGuestIsNamedLikeAContainerSession(t *testing.T) {
	h, fake := restartRig(t, "guest-a")
	h.sessions("guest-a 0 /srv/a")
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{})

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitFailure, h)

	contains(t, "blocker", h.stdout(), "BLOCKED guest-a: more than one session has this name")
	if fake.calls != 0 || h.count(guestWind) != 0 {
		t.Fatalf("a run with two sessions under one name wound something down: %v", h.ran())
	}
}

func TestRestartVMWithOnlyAGuestStillPlansAndRuns(t *testing.T) {
	h := guestRig(t)
	h.sessions()
	declareGuest(h)
	guestSays(h, guestDryRun, execx.Result{})

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Plan for 1 session(s)")
}

func TestRestartVMStopsBeforeTouchingAnythingOnAMalformedGuestDeclaration(t *testing.T) {
	h, fake := restartRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(guestsRel, "guest-a rsh worker\n")

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "restart-vm-guests", "line 1")
	if fake.calls != 0 || h.count("lxc-attach") != 0 {
		t.Fatalf("a run with a declaration it cannot read touched something: %v", h.ran())
	}
}

func TestRestartVMWithNoDeclarationReachesNoGuest(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	if h.count("lxc-attach") != 0 || h.count("ssh") != 0 {
		t.Fatalf("a guest nobody declared was reached: %v", h.ran())
	}
}

func TestRestartVMReadsTheDeclarationFromXDGConfigHomeWhenSet(t *testing.T) {
	h := guestRig(t)
	h.sessions()
	h.env["XDG_CONFIG_HOME"] = h.root + "/xdg"
	h.write("xdg/ccy/restart-vm-guests", "guest-a lxc-attach worker\n")
	guestSays(h, guestDryRun, execx.Result{})

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Plan for 1 session(s)")
}

func TestRestartVMReportsADeclarationThatCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	h := guestRig(t)
	h.sessions()
	path := h.write(guestsRel, "guest-a lxc-attach worker\n")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "restart-vm-guests")
}

func TestPostBootVerifyAsksADeclaredGuestItsOwnVerifyAndNotTheContainerVerb(t *testing.T) {
	h := guestRig(t)
	declareGuest(h)
	guestSays(h, guestVerify, execx.Result{Stdout: []byte("OK seat-1\n")})

	got := (&liveStages{app: h.app}).Verify(context.Background(), []string{"guest-a"})

	if len(got) != 1 || !got[0].OK || got[0].Session != "guest-a" {
		t.Fatalf("got %+v", got)
	}
	if h.count("tmux") != 0 {
		t.Fatalf("a guest was verified through the host's tmux: %v", h.ran())
	}
}

func TestPostBootVerifyFailsEverySessionWhenTheGuestDeclarationCannotBeRead(t *testing.T) {
	h := guestRig(t)
	h.write(guestsRel, "guest-a rsh worker\n")

	got := (&liveStages{app: h.app}).Verify(context.Background(), []string{"guest-a", "ccy-a"})

	if len(got) != 2 || got[0].OK || got[1].OK || !strings.Contains(got[0].Reason, "restart-vm-guests") {
		t.Fatalf("got %+v: sessions it cannot place are never reported well", got)
	}
}
