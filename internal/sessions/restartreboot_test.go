package sessions

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const rebootRel = "home/.config/ccy/restart-vm-reboot"

// quietHost is a machine with nothing in the way: every path is absent and every command clear.
type quietHost struct {
	present map[string]bool
	exits   map[string]int
}

func (q quietHost) Exists(path string) (bool, error) { return q.present[path], nil }

func (q quietHost) Exit(_ context.Context, argv []string) (int, error) {
	return q.exits[strings.Join(argv, " ")], nil
}

// elapseOutput is what systemd-analyze prints for one start at t, read in UTC.
func elapseOutput(t time.Time) []byte {
	return []byte("Normalized form: x\n    Next elapse: " + t.UTC().Format("Mon 2006-01-02 15:04:05") + " UTC\n")
}

// rebootRig is a restart rig whose machine has nothing in the way and whose reboot works.
func rebootRig(t *testing.T, recorded ...string) (*harness, *glancingFake) {
	t.Helper()
	h, fake := restartRig(t, recorded...)
	h.app.RebootHost = quietHost{}
	h.fake.On([]string{"systemctl", "reboot"}, execx.Result{})
	return h, fake
}

// plainRig is rebootRig for a test that does not look at the container wind-down's fake.
func plainRig(t *testing.T, recorded ...string) *harness {
	t.Helper()
	h, fake := rebootRig(t, recorded...)
	h.app.WindDown = fake
	return h
}

// quietWarning warns nobody and fails at nothing.
type quietWarning struct{}

func (quietWarning) GoingDown(context.Context, int) error { return nil }
func (quietWarning) Cancelled(context.Context) error      { return nil }

// warnings is the going-down warning, recorded: what each call was and how many sessions had
// been wound down when it was made.
type warnings struct {
	fake      *glancingFake
	downAt    []int
	downMins  []int
	cancelled int
	downErr   error
	cancelErr error
	// cancelCtxErr is the error of the context the withdrawal was made on.
	cancelCtxErr error
}

func (w *warnings) GoingDown(_ context.Context, minutes int) error {
	w.downAt = append(w.downAt, w.fake.calls)
	w.downMins = append(w.downMins, minutes)
	return w.downErr
}

func (w *warnings) Cancelled(ctx context.Context) error {
	w.cancelled++
	w.cancelCtxErr = ctx.Err()
	return w.cancelErr
}

// warned is plainRig with its warning recorded.
func warned(t *testing.T, recorded ...string) (*harness, *warnings) {
	t.Helper()
	h, fake := rebootRig(t, recorded...)
	h.app.WindDown = fake
	w := &warnings{fake: fake}
	h.app.Warning = w
	return h, w
}

func TestRestartVMFullRunWarnsEveryProjectBeforeAnySessionIsWoundDown(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	if len(w.downAt) != 1 || w.downAt[0] != 0 {
		t.Fatalf("the warning was made at wind-down count %v, want once and before the first", w.downAt)
	}
	if w.downMins[0] != int(defaultWindDownWait/time.Minute) {
		t.Fatalf("it said %d minutes, want the wind-down's own bound", w.downMins[0])
	}
	if w.cancelled != 0 {
		t.Fatalf("a run that rebooted withdrew its warning %d times", w.cancelled)
	}
}

func TestRestartVMFullRunSaysTheDeclaredNumberOfMinutes(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "notice 25\n")

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	if len(w.downMins) != 1 || w.downMins[0] != 25 {
		t.Fatalf("minutes = %v, want 25", w.downMins)
	}
}

func TestRestartVMFullRunDeclaredNoNoticeWarnsNobody(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "notice off\n")

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	if len(w.downAt) != 0 || w.cancelled != 0 {
		t.Fatalf("a declared-off warning was made anyway: %+v", w)
	}
}

func TestRestartVMFullRunWhoseWarningFailsWindsNothingDownAndReboots(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	w.downErr = errors.New("project-A has no hooks daemon command")

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "going-down warning", "project-A has no hooks daemon command")
	if w.fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a run whose warning failed went on: %v", h.ran())
	}
}

// A warning is delivered project by project, so one that failed may already have reached some:
// it is withdrawn too, and a withdrawal that fails is said beside the failure.
func TestRestartVMFullRunWhoseWarningFailedPartWayWithdrawsWhatReachedSomeone(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	w.downErr = errors.New("project-B daemon exited 1")
	w.cancelErr = errors.New("project-A daemon did not answer")

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if w.cancelled != 1 {
		t.Fatalf("the warning was withdrawn %d times, want once", w.cancelled)
	}
	contains(t, "said", h.stderr(), "project-B daemon exited 1", "could not be withdrawn", "project-A daemon did not answer")
}

func TestRestartVMFullRunThatIsRefusedWarnsNobody(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.app.RebootHost = quietHost{present: map[string]bool{restartvm.ScheduledShutdownPath: true}}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if len(w.downAt) != 0 || w.cancelled != 0 {
		t.Fatalf("a refused run warned the sessions: %+v", w)
	}
}

func TestRestartVMFullRunWithdrawsTheWarningWhenASessionDidNotCompact(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	w.fake.answers["ccy-a"] = sessclose.Result{Outcome: sessclose.Unfinished, Note: "still in a turn"}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if w.cancelled != 1 {
		t.Fatalf("the warning was withdrawn %d times, want once", w.cancelled)
	}
}

func TestRestartVMFullRunWithdrawsTheWarningWhenTheRebootFails(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.fake.On([]string{"systemctl", "reboot"}, execx.Result{ExitCode: 1, Stderr: []byte("Access denied\n")})

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if w.cancelled != 1 {
		t.Fatalf("the warning was withdrawn %d times, want once", w.cancelled)
	}
}

// A run stopped by a signal is the one most in need of withdrawing its warning, and a cancelled
// context would stop the withdrawal's own commands from starting.
func TestRestartVMWithdrawsTheWarningOnAContextTheRunsCancellationDoesNotReach(t *testing.T) {
	h, w := warned(t, "ccy-a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	h.app.withdrawWarning(ctx)

	if w.cancelled != 1 || w.cancelCtxErr != nil {
		t.Fatalf("withdrawn %d times on a context whose error was %v", w.cancelled, w.cancelCtxErr)
	}
}

func TestRestartVMFullRunSaysSoWhenItCannotWithdrawTheWarning(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	w.fake.answers["ccy-a"] = sessclose.Result{Outcome: sessclose.Unfinished, Note: "still in a turn"}
	w.cancelErr = errors.New("project-A daemon did not answer")

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "could not be withdrawn", "project-A daemon did not answer")
}

func TestRestartVMDryRunSaysHowLongItWouldWarnAndWarnsNobody(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Notice: going-down, 10 minutes before the wind-down")
	if len(w.downAt) != 0 {
		t.Fatalf("a dry run warned: %+v", w)
	}
}

func TestRestartVMDryRunSaysWhenTheNoticeIsDeclaredOff(t *testing.T) {
	h, w := warned(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "notice off\n")

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Notice: off")
	if len(w.downAt) != 0 {
		t.Fatalf("a dry run warned: %+v", w)
	}
}

func TestRestartVMFullRunWindsEverySessionDownAndRebootsOnce(t *testing.T) {
	h := plainRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/b")

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	contains(t, "rows", h.stdout(), "ccy-a COMPACTED", "ccy-b COMPACTED")
	contains(t, "said", h.stderr(), "reboot was requested", "in-vm")
	if h.count("systemctl reboot") != 1 {
		t.Fatalf("the reboot ran %d times: %v", h.count("systemctl reboot"), h.ran())
	}
}

func TestRestartVMFullRunKeepsTheStateBeforeItRebootsNotAfter(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.app.RebootHost = quietHost{}
	h.sessions("ccy-a 0 /srv/a")
	stateThere := false
	h.fake.OnFunc([]string{"systemctl", "reboot"}, func(execx.Cmd) (execx.Result, error) {
		_, err := os.Stat(stateFileOf(t, h))
		stateThere = err == nil
		return execx.Result{}, nil
	})

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	if !stateThere {
		t.Fatal("the machine was rebooted before the state the post-boot half needs was kept")
	}
}

func TestRestartVMFullRunNeverRebootsWhenTheStateCannotBeKept(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	if err := os.MkdirAll(stateFileOf(t, h), 0o700); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if h.count("systemctl reboot") != 0 {
		t.Fatalf("rebooted with nowhere to keep the state: %v", h.ran())
	}
}

func TestRestartVMFullRunDoesNotRebootWhenASessionDidNotCompact(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/b")
	fake.answers["ccy-b"] = sessclose.Result{Outcome: sessclose.Unfinished, Note: "it was still in a turn"}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "rows", h.stdout(), "ccy-b NOT-COMPACTED it was still in a turn")
	if h.count("systemctl reboot") != 0 {
		t.Fatalf("rebooted past a failed barrier: %v", h.ran())
	}
}

func TestRestartVMFullRunTouchesNothingWhenASessionBlocks(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a", "ccy-c 0 /srv/c")

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a blocked run touched something: %v", h.ran())
	}
}

func TestRestartVMFullRunRefusesWhileAShutdownIsScheduledAndTouchesNothing(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.app.RebootHost = quietHost{present: map[string]bool{restartvm.ScheduledShutdownPath: true}}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "blocker", h.stdout(), "BLOCKED reboot", "shutdown is already scheduled")
	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a run held off by another tool touched something: %v", h.ran())
	}
}

func TestRestartVMFullRunRefusesWhileADeclaredSignalHoldsItOff(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "busy-path /run/example/sweep.lock\nbusy-command /bin/drain --quiet\n")
	h.app.RebootHost = quietHost{present: map[string]bool{"/run/example/sweep.lock": true}, exits: map[string]int{"/bin/drain --quiet": 0}}

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "blockers", h.stdout(), "/run/example/sweep.lock", "/bin/drain --quiet")
	if fake.calls != 0 {
		t.Fatalf("wound down with a declared signal holding the reboot off: %v", h.ran())
	}
}

func TestRestartVMFullRunShowsAWantedFlagAndGoesOn(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "wanted-path /var/run/reboot-required\n")
	h.app.RebootHost = quietHost{present: map[string]bool{"/var/run/reboot-required": true}}

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	contains(t, "said", h.stdout(), "a reboot is wanted: /var/run/reboot-required exists")
	if h.count("systemctl reboot") != 1 {
		t.Fatalf("a wanted flag held the reboot off: %v", h.ran())
	}
}

func TestRestartVMFullRunInsideAWindowRefusesNamesTheEarliestClearTimeAndTouchesNothing(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "window sweep | Mon *-*-* 04:30:00 | 3h | 10m\n")
	started := h.app.Now().Add(-10 * time.Minute)
	h.fake.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: elapseOutput(started)})

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stdout(), "sweep", "earliest")
	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a run inside a window touched something: %v", h.ran())
	}
}

func TestRestartVMFullRunRefusesWhenAWindowStartsWhileTheWindDownIsStillRunning(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "window sweep | Mon *-*-* 04:30:00 | 1m\n")
	// The window starts in three minutes: the wind-down begins now and the reboot follows it,
	// so the time the reboot may be reached is already inside the window.
	h.fake.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: elapseOutput(h.app.Now().Add(3 * time.Minute))})

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a window starting inside the wind-down was not kept out of: %v", h.ran())
	}
}

// laterBusyHost is clear when first asked and has a shutdown scheduled by the time it is asked
// again: another tool scheduled one while the sessions were winding down.
type laterBusyHost struct{ asked *int }

func (l laterBusyHost) Exists(path string) (bool, error) {
	if path != restartvm.ScheduledShutdownPath {
		return false, nil
	}
	*l.asked++
	return *l.asked > 1, nil
}

func (laterBusyHost) Exit(context.Context, []string) (int, error) { return 1, nil }

func TestRestartVMFullRunAsksAgainBeforeTheRebootAndDoesNotRebootIntoAShutdownScheduledMeanwhile(t *testing.T) {
	h := guestRig(t, "ccy-a")
	asked := 0
	h.app.RebootHost = laterBusyHost{asked: &asked}
	h.sessions("ccy-a 0 /srv/a")
	h.fake.On([]string{"systemctl", "reboot"}, execx.Result{})

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "shutdown is already scheduled")
	if h.count("systemctl reboot") != 0 {
		t.Fatalf("rebooted although another tool scheduled a shutdown during the wind-down: %v", h.ran())
	}
}

func TestRestartVMFullRunOutsideEveryWindowGoesOn(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "window sweep | Mon *-*-* 04:30:00 | 30m | 10m\n")
	h.fake.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: elapseOutput(h.app.Now().Add(20 * time.Hour))})

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	if h.count("systemctl reboot") != 1 {
		t.Fatalf("a window a day away held the reboot off: %v", h.ran())
	}
}

func TestRestartVMFullRunUsesTheDeclaredHookAndNotSystemctl(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.app.RebootHost = quietHost{}
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "hook /usr/local/sbin/outside-reboot --vm one\n")
	h.fake.On([]string{"/usr/local/sbin/outside-reboot", "--vm", "one"}, execx.Result{})

	exitCodeIs(t, h.run("restart-vm"), term.ExitOK, h)

	contains(t, "said", h.stderr(), "outside-hook")
	if h.count("/usr/local/sbin/outside-reboot --vm one") != 1 || h.count("systemctl") != 0 {
		t.Fatalf("ran %v", h.ran())
	}
}

func TestRestartVMFullRunReportsARebootThatFailed(t *testing.T) {
	h := guestRig(t, "ccy-a")
	h.app.RebootHost = quietHost{}
	h.sessions("ccy-a 0 /srv/a")
	h.fake.On([]string{"systemctl", "reboot"}, execx.Result{ExitCode: 1, Stderr: []byte("Access denied\n")})

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "systemctl reboot", "Access denied")
}

func TestRestartVMStopsBeforeTouchingAnythingOnAMalformedRebootDeclaration(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "timer x | *:0 | 1m\n")

	exitCodeIs(t, h.run("restart-vm"), term.ExitFailure, h)

	contains(t, "said", h.stderr(), "restart-vm-reboot", "line 1")
	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a run with a declaration it cannot read touched something: %v", h.ran())
	}
}

func TestRestartVMDryRunPrintsTheRouteTheWindowsAndTheRebootTime(t *testing.T) {
	h, fake := rebootRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "window sweep | Mon *-*-* 04:30:00 | 30m | 10m\n")
	h.fake.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: elapseOutput(h.app.Now().Add(20 * time.Hour))})

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)

	contains(t, "plan", h.stdout(), "Plan for 1 session(s)", "Route: in-vm", "sweep", "Reboot at ")
	if fake.calls != 0 || h.count("systemctl reboot") != 0 {
		t.Fatalf("a dry run changed something: %v", h.ran())
	}
}

func TestRestartVMDryRunExitsOneWhenTheRebootIsClearOnlyLaterAsTheFullRunDoes(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "window sweep | Mon *-*-* 04:30:00 | 3h | 10m\n")
	h.fake.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: elapseOutput(h.app.Now().Add(-10 * time.Minute))})

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)

	contains(t, "plan", h.stdout(), "Reboot at ", "earliest")
}

func TestRestartVMDryRunRefusesAndSaysWhatHoldsTheRebootOff(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.app.RebootHost = quietHost{present: map[string]bool{restartvm.ScheduledShutdownPath: true}}

	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)

	contains(t, "blocker", h.stdout(), "BLOCKED reboot", "shutdown is already scheduled")
}

func TestRestartVMNoRebootDoesNotReadTheRebootDeclarationAtAll(t *testing.T) {
	h := plainRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.write(rebootRel, "this is not a declaration\n")

	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitOK, h)

	if h.count("systemctl reboot") != 0 {
		t.Fatalf("--no-reboot rebooted: %v", h.ran())
	}
}

func TestRestartVMTakesAtMostOneMode(t *testing.T) {
	h := newHarness(t)
	installGlancing(h)

	exitCodeIs(t, h.run("restart-vm", "--dry-run", "--no-reboot"), term.ExitUsage, h)

	contains(t, "usage", h.stderr(), "at most one of")
	if h.count("systemctl") != 0 {
		t.Fatalf("a usage mistake ran %v", h.ran())
	}
}
