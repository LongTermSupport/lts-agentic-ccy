package tokenfailover

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// The project directories are real, since the hooks daemon's evidence is read from them; TestMain
// makes them under a temporary directory and newRig empties them for each test.
var dirA, dirB string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	root, err := os.MkdirTemp("", "tokenfailover-work")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	dirA, dirB = filepath.Join(root, "proj-a"), filepath.Join(root, "proj-b")
	code := m.Run()

	if err := os.RemoveAll(root); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return code
}

// restoreOnto is what the restore service does after a move: the session is back, new born, on a token.
func (r *rig) restoreOnto(token string) {
	r.tmux["ccy-a"] = "1796731300:" + dirA
	r.containers["ccy-session=ccy-a"] = []string{token}
	r.containers["ccy-project="+registry.ProjectName(dirA)] = []string{token}
}

func (r *rig) stateDir() state { return state{dir: filepath.Join(r.base, "token-failover")} }

func contains(t *testing.T, what, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s: %q lacks %q", what, text, want)
		}
	}
}

// A session on a token with room is left alone, and the run says what it read (C4).
func TestQuietSessionIsOK(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.lines[0], "token-usage READ ") || !strings.HasPrefix(res.line("ccy-a"), "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("a quiet session was touched: %v %v", r.killed, r.restores)
	}
}

// lts-agentic-ccy#222: a host cc seat listed beside a ccy session is read, and left alone: it
// runs on the host, with no container to move, so the failover never ends or restores it.
func TestAHostCcSeatInTheListsIsLeftAlone(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("cc-b", dirB, "alpha", "beta")
	// A record naming a token the report puts over the limit: a ccy session would be moved off it
	// and its record rewritten.
	record := registry.Record{Name: "cc-b", Dir: dirB, Launcher: "cc", Prefix: "cc", Restore: true, Args: []string{"--token", "beta"}}
	r.must(r.store.Write(record))
	r.setUsage(map[string]float64{"alpha": 10, "beta": 95})
	delete(r.containers, "ccy-session=cc-b")
	r.snapshot(dirB, 100)

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a OK ") {
		t.Fatalf("the ccy session beside it is judged as ever: %+v", res)
	}

	if !strings.HasPrefix(res.line("cc-b"), "cc-b UNKNOWN ") || !strings.Contains(res.line("cc-b"), "host cc seat") {
		t.Fatalf("the cc seat is named, as one the failover does not move: %q", res.line("cc-b"))
	}

	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("a cc seat was moved: %v %v", r.killed, r.restores)
	}

	got, err := r.store.Get("cc-b")
	if err != nil || !slices.Equal(got.Args, record.Args) {
		t.Fatalf("the cc seat's record is rewritten: %+v, %v", got, err)
	}
}

// A running host cc seat with no record, its pane at the launcher's exit, is not taken for a
// session that lost its record: nothing is ended or declared for it.
func TestAHostCcSeatWithNoRecordIsNotRedeclared(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.lists = "ccy-a alpha beta\ncc-c alpha beta\n"
	r.tmux["cc-c"] = fmt.Sprintf("%d:%s", now-3600, dirB)
	r.panes["cc-c"] = "ccy exited with status 1. Press Enter to close this session.\n"

	res := r.run()
	if !strings.HasPrefix(res.line("cc-c"), "cc-c UNKNOWN ") {
		t.Fatalf("got %q", res.line("cc-c"))
	}

	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("a cc seat with no record was ended or declared: %v %v", r.killed, r.restores)
	}
}

// E6: the lists file missing or malformed, or another run holding the lock, is exit 5.
func TestInputsAndLockAreExit5(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.lists = "ccy-a\n"

	if res := r.run(); res.code != 5 || !strings.Contains(res.err, "token lists") {
		t.Fatalf("malformed lists: %+v", res)
	}

	r.lists = "ccy-a alpha\nccy-a beta\n"

	if res := r.run(); res.code != 5 {
		t.Fatalf("a session listed twice: %+v", res)
	}

	r.lists = ""

	st := r.stateDir()
	r.must(st.ensure())

	held, err := st.lock()
	r.must(err)

	if res := r.run(); res.code != 5 || !strings.Contains(res.err, "lock") {
		t.Fatalf("lock held: %+v", res)
	}

	r.must(held.release())

	if err := os.Remove(filepath.Join(r.base, "session-token-lists")); err != nil {
		t.Fatal(err)
	}

	r.skipLists = true

	if res := r.run(); res.code != 5 {
		t.Fatalf("lists missing: %+v", res)
	}
}

// E7: a launcher that cannot be named is an unreadable report with its cause.
func TestUsageWithNoNameableLauncher(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.env[registry.LauncherDirEnv] = "not/absolute"

	res := r.run()
	if res.code != 4 || !strings.HasPrefix(res.lines[0], "token-usage UNREADABLE ") || !strings.Contains(res.lines[0], registry.LauncherDirEnv) {
		t.Fatalf("got %+v", res)
	}
}

// E7: a usage report that cannot be read is exit 4 and judges no record, but a running session's own evidence still counts.
func TestUnreadableReport(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.usageCode = 1

	res := r.run()
	if res.code != 4 || !strings.HasPrefix(res.lines[0], "token-usage UNREADABLE ") {
		t.Fatalf("got %+v", res)
	}

	r.usageCode = 0
	r.usage = "not json"

	if res := r.run(); res.code != 4 || !strings.HasPrefix(res.lines[0], "token-usage UNREADABLE its output is not JSON") {
		t.Fatalf("not json: %+v", res)
	}
}

// E17, E9, E13: a limited session is moved: its record rewritten, a hard limit noted, the tmux
// session ended, the restore started and the new session confirmed.
func TestMoveHappyPath(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "line", res.line("ccy-a"), "alpha", "beta")

	if got := r.tokenOf("ccy-a"); got != "beta" {
		t.Fatalf("record on %s", got)
	}

	if !slices.Equal(r.killed, []string{"ccy-a"}) || !slices.Equal(r.restores, []bool{true}) {
		t.Fatalf("killed %v restores %v", r.killed, r.restores)
	}

	st := r.stateDir()
	if got := holdOf(t, st, now); !got.held {
		t.Fatal("a hard limit did not note the old token")
	}

	if _, found, err := st.moved("ccy-a"); err != nil || found {
		t.Fatalf("a finished move keeps no copy: %v %v", found, err)
	}
}

// E13: --move-at below 100 moves at that reading without noting the token out of usage.
func TestMoveAtMovesWithoutNotingTheToken(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.setUsage(map[string]float64{"alpha": 60})
	r.onRestore = func() { r.restoreOnto("beta") }

	if res := r.run("--max-usage", "90"); !strings.HasPrefix(res.line("ccy-a"), "ccy-a OK ") {
		t.Fatalf("below --move-at: %+v", res)
	}

	res := r.run("--max-usage", "90", "--move-at", "50")
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("at --move-at: %+v", res)
	}

	if got := holdOf(t, r.stateDir(), now); got.held {
		t.Fatal("a soft move noted the token out of usage")
	}
}

// E13: a token the usage report reads used up makes the session limited, whatever the project recorded.
func TestUsedUpReadingLimitsTheSession(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.setUsage(map[string]float64{"alpha": 100})
	r.onRestore = func() { r.restoreOnto("beta") }

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}

	if until := holdOfUntil(t, r.stateDir(), "alpha"); until != 1796742000 {
		t.Fatalf("noted until %d, want the reset", until)
	}
}

func holdOfUntil(t *testing.T, st state, token string) int64 {
	t.Helper()

	until, _, err := st.exhaustedUntil(token, now)
	if err != nil {
		t.Fatal(err)
	}

	return until
}

// E14: the next token is the first other listed name with a dated file, not noted out of usage,
// not shown busy by another session, and reading ok.
func TestNextTokenSkipsNotedBusyAndOver(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta", "gamma", "delta", "epsilon")
	r.seat("ccy-b", dirB, "gamma", "alpha")
	r.snapshot(dirA, 100)
	r.snapshot(dirB, 96)
	r.containers["ccy-session=ccy-b"] = []string{"gamma"}
	r.containers["ccy-project="+registry.ProjectName(dirB)] = []string{"gamma"}
	r.setUsage(map[string]float64{"delta": 80})
	r.must(r.stateDir().ensure())
	r.must(r.stateDir().noteExhausted("beta", now+3600, now))
	r.onRestore = func() { r.restoreOnto("epsilon") }

	res := r.run()
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") || r.tokenOf("ccy-a") != "epsilon" {
		t.Fatalf("beta is noted, gamma busy on ccy-b, delta over: got %+v on %s", res, r.tokenOf("ccy-a"))
	}

	// A token whose files are all dated today or earlier is not usable.
	r2 := newRig(t)
	r2.seat("ccy-a", dirA, "alpha", "beta", "gamma")
	r2.snapshot(dirA, 100)
	r2.put(filepath.Join(r2.tokenPool(), "beta.2026-12-08.token"), "")
	r2.must(os.Remove(filepath.Join(r2.tokenPool(), "beta.2027-06-01.token")))
	r2.onRestore = func() { r2.restoreOnto("gamma") }

	if res := r2.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") || r2.tokenOf("ccy-a") != "gamma" {
		t.Fatalf("an expired token file: %+v", res)
	}
}

// E14: failing that the first token not over is a last resort (exit 4); none is NO-HEADROOM (exit 1),
// except a list with no other name (exit 0, said on the line).
func TestLastResortAndNoHeadroom(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.usage = `{"schema": 1, "tokens": [{"name": "alpha", "status": "ok", "five_hour_pct": 10, "seven_day_pct": 5},
	 {"name": "beta", "status": "unavailable", "reason": "no login", "five_hour_pct": null, "seven_day_pct": null}]}`
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if res.code != 4 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") || !strings.Contains(res.line("ccy-a"), "LAST RESORT") {
		t.Fatalf("last resort: %+v", res)
	}

	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.setUsage(map[string]float64{"beta": 90})

	if res := r.run(); res.code != 1 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a NO-HEADROOM ") || len(r.killed) != 0 {
		t.Fatalf("no headroom: %+v", res)
	}

	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha")
	r.snapshot(dirA, 100)

	res = r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a NO-HEADROOM ") || !strings.Contains(res.line("ccy-a"), "no other") {
		t.Fatalf("a list with one name: %+v", res)
	}
}

// E15: a limited session is refused, exit 3, when restore is off, it was a Quick Launch, the restore
// would start another recorded session, or its screen is not ready.
func TestRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(r *rig)
		why   string
	}{
		{"restore off", func(r *rig) { r.must(r.store.SetRestore("ccy-a", false)) }, "restore"},
		{"quick launch", func(r *rig) {
			rec, err := r.store.Get("ccy-a")
			r.must(err)

			rec.Args = []string{"--no-ssh"}
			r.must(r.store.Write(rec))
		}, "Quick Launch"},
		{"another session would start", func(r *rig) {
			r.must(r.store.Write(registry.Record{
				Name: "ccy-x", Dir: dirB, Launcher: "claude-yolo", Prefix: "ccy", Restore: true, FreshIfNoConversation: true,
				Args: []string{"--token", "alpha"},
			}))
		}, "ccy-x"},
		{"screen not ready", func(r *rig) {
			r.panes["ccy-a"] = strings.Repeat("─", 60) + "\n❯ half a sentence\n" + strings.Repeat("─", 60) + "\n"
		}, "screen"},
	}

	for _, c := range cases {
		r := newRig(t)
		r.seat("ccy-a", dirA, "alpha", "beta")
		r.snapshot(dirA, 100)
		c.setup(r)

		res := r.run()
		if res.code != 3 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a REFUSED ") || !strings.Contains(res.line("ccy-a"), c.why) {
			t.Errorf("%s: got %+v", c.name, res)
		}

		if len(r.killed) != 0 {
			t.Errorf("%s: a refused session was ended", c.name)
		}
	}

	// A record the restore would refuse is not one it would start.
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.must(r.store.Write(registry.Record{
		Name: "ccy-y", Dir: dirB, Launcher: "claude-yolo", Prefix: "ccy", Restore: true, Args: []string{"--token", "alpha"},
	}))
	r.onRestore = func() { r.restoreOnto("beta") }

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Errorf("a refused record blocked the move: %+v", res)
	}
}

// E16: the first sight of a limit starts the wait, a later run moves when it has passed, another
// tmux session of the name starts it again, and a dry run records nothing.
func TestCooldown(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.env["CCY_TOKEN_FAILOVER_COOLDOWN"] = "480"
	r.env["CCY_TOKEN_FAILOVER_JITTER"] = "300"
	r.onRestore = func() { r.restoreOnto("beta") }

	if res := r.run("--dry-run"); !strings.HasPrefix(res.line("ccy-a"), "ccy-a COOLDOWN 780s left: ") {
		t.Fatalf("dry run: %+v", res)
	}

	if _, found, err := r.stateDir().cooldown("ccy-a"); err != nil || found {
		t.Fatalf("a dry run recorded the wait: %v %v", found, err)
	}

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a COOLDOWN 780s left: ") || len(r.killed) != 0 {
		t.Fatalf("first sight: %+v", res)
	}

	got, found, err := r.stateDir().cooldown("ccy-a")
	if err != nil || !found || got != (cooldown{created: itoa(now - 3600), first: now, jitter: 300}) {
		t.Fatalf("record %+v %v %v", got, found, err)
	}

	r.clock = now + 500
	if res := r.run(); !strings.Contains(res.line("ccy-a"), "280s left") {
		t.Fatalf("part way: %+v", res)
	}

	// The same name born again restarts the wait.
	r.tmux["ccy-a"] = itoa(now-120) + ":" + dirA
	r.clock = now + 900

	if res := r.run(); !strings.Contains(res.line("ccy-a"), "780s left") || !strings.Contains(res.line("ccy-a"), "another") {
		t.Fatalf("born again: %+v", res)
	}

	r.clock += 800

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("after the wait: %+v", res)
	}

	if _, found, err := r.stateDir().cooldown("ccy-a"); err != nil || found {
		t.Fatalf("a moved session keeps its wait: %v %v", found, err)
	}
}

// E16: a session no longer limited has its wait cleared.
func TestCooldownClearsWhenNotLimited(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.must(r.stateDir().ensure())
	r.must(r.stateDir().setCooldown("ccy-a", cooldown{created: itoa(now - 3600), first: now - 10, jitter: 1}))

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	if _, found, err := r.stateDir().cooldown("ccy-a"); err != nil || found {
		t.Fatalf("wait kept: %v %v", found, err)
	}
}

// E17: a move whose old container does not go is FAILED; one whose session does not come back is UNCONFIRMED.
func TestMoveFailures(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onRestore = func() {}
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "kill-session"}, func(c execx.Cmd) (execx.Result, error) {
		r.killed = append(r.killed, strings.TrimPrefix(c.Args[len(c.Args)-1], "="))
		delete(r.tmux, "ccy-a")

		return execx.Result{}, nil
	})

	res := r.run()
	if res.code != 2 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") {
		t.Fatalf("old container stays: %+v", res)
	}

	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onRestore = func() {}

	res = r.run()
	if res.code != 6 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a UNCONFIRMED ") {
		t.Fatalf("no session back: %+v", res)
	}
}

// E17: a record the trampoline deleted when the session ended is put back.
func TestMovePutsBackADeletedRecord(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onKill = func(string) { r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-a"))) }
	r.onRestore = func() { r.restoreOnto("beta") }

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}

	if got := r.tokenOf("ccy-a"); got != "beta" {
		t.Fatalf("the put-back record is on %s", got)
	}
}

// E17: the record is put back only once nothing of the ended session's panes is left to remove it.
func TestTheRecordIsPutBackOnceThePanesProcessesHaveEnded(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.fake.On([]string{"tmux", "-L", "ccy", "list-panes"}, execx.Result{Stdout: []byte("ccy-a:4000\n")})
	record := filepath.Join(r.base, "sessions", "ccy-a")
	r.children = func(int) ([]int, error) { return []int{4001}, nil }

	looked := 0
	r.alive = func(pid int) (bool, error) {
		if pid != 4001 {
			return false, nil
		}

		if looked++; looked < 3 {
			return true, nil
		}

		r.must(os.Remove(record)) // the launcher's last act

		return false, nil
	}
	r.onRestore = func() {
		_, err := os.Stat(record)
		r.must(err)
		r.restoreOnto("beta")
	}

	if res := r.run(); !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") || looked != 3 {
		t.Fatalf("looked %d times, got %+v", looked, res)
	}
}

func TestASessionWhoseProcessDoesNotEndIsAFailedMove(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.fake.On([]string{"tmux", "-L", "ccy", "list-panes"}, execx.Result{Stdout: []byte("ccy-a:4000\n")})
	r.alive = func(int) (bool, error) { return true, nil }
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if res.code != 2 || !strings.Contains(res.line("ccy-a"), "process 4000 of its pane is still running") || len(r.restores) != 0 {
		t.Fatalf("restores %v, got %+v", r.restores, res)
	}

	// With the record removed by the kill, the run that gave up does not put it back.
	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.fake.On([]string{"tmux", "-L", "ccy", "list-panes"}, execx.Result{Stdout: []byte("ccy-a:4000\n")})
	r.alive = func(int) (bool, error) { return true, nil }
	r.onKill = func(name string) { r.must(os.Remove(filepath.Join(r.base, "sessions", name))) }

	res = r.run()
	if _, err := r.store.Get("ccy-a"); err == nil || res.code != 2 || len(r.restores) != 0 {
		t.Fatalf("record %v, restores %v, got %+v", err, r.restores, res)
	}
}

// E19: an interrupt does not cut the wait for the ended session's processes: the record goes back
// only once they are gone.
func TestAnInterruptedMoveStillWaitsOutThePanesProcesses(t *testing.T) {
	for _, c := range []struct {
		name   string
		atKill bool
	}{{"just after the kill", true}, {"during the wait", false}} {
		t.Run(c.name, func(t *testing.T) { interruptWhileProcessesLive(t, c.atKill) })
	}
}

// interruptWhileProcessesLive moves a session whose pane's process ends on the third look,
// removing the record as it goes, with TERM arriving at the kill or at the first look.
func interruptWhileProcessesLive(t *testing.T, atKill bool) {
	t.Helper()

	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.fake.On([]string{"tmux", "-L", "ccy", "list-panes"}, execx.Result{Stdout: []byte("ccy-a:4000\n")})
	record := filepath.Join(r.base, "sessions", "ccy-a")

	if atKill {
		r.onKill = func(string) { r.interrupts <- syscall.SIGTERM }
	}

	looked := 0
	r.alive = func(int) (bool, error) {
		if looked++; looked == 1 && !atKill {
			r.interrupts <- syscall.SIGTERM
		}

		if looked < 3 {
			return true, nil
		}

		r.must(os.Remove(record)) // the launcher's last act

		return false, nil
	}

	res := r.run()
	if res.code != 2 || !strings.Contains(res.line("ccy-a"), "interrupted") || looked != 3 {
		t.Fatalf("looked %d times, got %+v", looked, res)
	}

	if _, err := r.store.Get("ccy-a"); err != nil || !slices.Equal(r.restores, []bool{false}) {
		t.Fatalf("record %v, restores %v", err, r.restores)
	}
}

// E18: a session not running with a moved/ copy is FAILED and its record put back; with neither
// session, record nor copy it is NOT-RUNNING.
func TestNotRunning(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("ccy-b", dirB, "alpha", "beta")

	raw, err := os.ReadFile(filepath.Join(r.base, "sessions", "ccy-a"))
	r.must(err)

	r.must(r.stateDir().ensure())
	r.must(r.stateDir().keepMoved("ccy-a", raw))
	r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-a")))
	delete(r.tmux, "ccy-a")
	delete(r.tmux, "ccy-b")
	r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-b")))

	res := r.run()
	if res.code != 2 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") || !strings.HasPrefix(res.line("ccy-b"), "ccy-b NOT-RUNNING ") {
		t.Fatalf("got %+v", res)
	}

	if got := r.tokenOf("ccy-a"); got != "alpha" {
		t.Fatalf("record put back on %s", got)
	}
}

// A record marked restore off after the move began is newer than the copy, so the copy does not
// replace it: putting it back would have a boot start a session somebody stopped (issue 234).
func TestNotRunningKeepsARecordMarkedRestoreOffSince(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	path := filepath.Join(r.base, "sessions", "ccy-a")

	raw, err := r.store.Raw("ccy-a")
	r.must(err)
	off := []byte(strings.Replace(string(raw), "restore=yes\n", "restore=no\n", 1))

	r.must(r.stateDir().ensure())
	r.must(r.stateDir().keepMoved("ccy-a", raw))
	r.must(rootfs.WriteFile(path, off, 0o600))
	delete(r.tmux, "ccy-a")

	res := r.run()
	if res.code != 2 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	kept, err := r.store.Raw("ccy-a")
	r.must(err)
	if string(kept) != string(off) {
		t.Fatalf("the record became %q", kept)
	}
	if _, found, err := r.stateDir().moved("ccy-a"); err != nil || found {
		t.Fatalf("the stale copy is still held: %v %v", found, err)
	}
}

// E19: an interrupt mid-move prints the phase reached; once the session was ended the record is
// put back and the restore asked to start without waiting. Exit 2.
func TestInterruptedMove(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onKill = func(name string) {
		r.must(os.Remove(filepath.Join(r.base, "sessions", name)))
		r.interrupts <- syscall.SIGTERM
	}

	res := r.run()
	if res.code != 2 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") || !strings.Contains(res.line("ccy-a"), "interrupted") {
		t.Fatalf("got %+v", res)
	}

	if _, err := r.store.Get("ccy-a"); err != nil {
		t.Fatalf("the record was not put back: %v", err)
	}

	if !slices.Equal(r.restores, []bool{false}) {
		t.Fatalf("the restore was not asked to start without waiting: %v", r.restores)
	}
}

// A record read earlier in a run and written again (as an interrupted move does) does not turn
// restore back on when the record has been marked off since (issue 234).
func TestWritingAnEarlierRecordKeepsRestoreOffMarkedSince(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	earlier, err := r.store.Get("ccy-a")
	r.must(err)
	r.must(r.store.SetRestore("ccy-a", false))

	r.must((&runner{store: r.store}).writeKeepingOff(earlier))

	rec, err := r.store.Get("ccy-a")
	r.must(err)
	if rec.Restore {
		t.Fatal("the earlier record turned restore back on")
	}
}

// A session marked restore off after the run read its record is not moved: a move ends it and
// writes its record again, which would have a boot start it (issue 234).
func TestASessionMarkedRestoreOffSinceTheLookIsNotMoved(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onCapture = func() {
		r.must(r.store.SetRestore("ccy-a", false))
		r.onCapture = nil
	}

	res := r.run()

	rec, err := r.store.Get("ccy-a")
	r.must(err)
	if rec.Restore || r.tokenOf("ccy-a") != "alpha" || len(r.killed) != 0 {
		t.Fatalf("got %+v: restore %v on token %s, killed %v", res, rec.Restore, r.tokenOf("ccy-a"), r.killed)
	}
}

// E20, E21: every run judges the token each record names: over, used up or noted out of usage is
// retargeted to the next token; a line that would be OK or NOT-RUNNING becomes RETARGETED, any
// other gains the note.
func TestRecordRetarget(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("ccy-b", dirB, "alpha", "beta")
	delete(r.tmux, "ccy-b")
	r.setUsage(map[string]float64{"alpha": 80})

	res := r.run("--dry-run")
	if !strings.HasPrefix(res.line("ccy-b"), "ccy-b WOULD-RETARGET ") || r.tokenOf("ccy-b") != "alpha" {
		t.Fatalf("dry run: %+v", res)
	}

	res = r.run()
	if !strings.HasPrefix(res.line("ccy-b"), "ccy-b RETARGETED ") || r.tokenOf("ccy-b") != "beta" {
		t.Fatalf("not running: %+v", res)
	}

	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a RETARGETED ") || r.tokenOf("ccy-a") != "beta" {
		t.Fatalf("a running session that is fine now: %+v", res)
	}

	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha")
	r.setUsage(map[string]float64{"alpha": 100})

	if res := r.run(); res.code != 1 {
		t.Fatalf("a used-up record with nowhere to go: %+v", res)
	}
}

// E20: Quick Launch, restore=no, two tokens and a record already moved this run are never retargeted.
func TestRecordRetargetSkips(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("ccy-b", dirB, "alpha", "beta")
	r.must(r.store.SetRestore("ccy-a", false))

	rec, err := r.store.Get("ccy-b")
	r.must(err)

	rec.Args = []string{"--token", "alpha", "--token", "beta"}
	r.must(r.store.Write(rec))
	r.setUsage(map[string]float64{"alpha": 80})

	r.run()

	if r.tokenOf("ccy-a") != "alpha" {
		t.Fatal("a restore=no record was retargeted")
	}

	rec, err = r.store.Get("ccy-b")
	r.must(err)

	if !slices.Equal(rec.Args, []string{"--token", "alpha", "--token", "beta"}) {
		t.Fatalf("a two-token record was rewritten: %v", rec.Args)
	}
}

// E12, E11, E10: what a running session cannot be judged on is UNKNOWN, naming why.
func TestUnknown(t *testing.T) {
	cases := []struct {
		name  string
		setup func(r *rig)
		why   string
	}{
		{"no evidence files", func(r *rig) {
			r.must(os.Remove(filepath.Join(dirA, ".claude", "hooks-daemon", "untracked", "usage-snapshot.json")))
		}, "usage-snapshot"},
		{"unparsable evidence", func(r *rig) {
			r.put(filepath.Join(dirA, ".claude", "hooks-daemon", "untracked", "usage-snapshot.json"), "{")
		}, "not JSON"},
		{"no daemon directory", func(r *rig) { r.must(os.RemoveAll(filepath.Join(dirA, ".claude"))) }, "runtime directory"},
		{"two containers", func(r *rig) { r.containers["ccy-session=ccy-a"] = []string{"alpha", "alpha"} }, "container"},
		{"no container", func(r *rig) { r.containers["ccy-session=ccy-a"] = nil }, "container"},
		{"empty label", func(r *rig) { r.containers["ccy-session=ccy-a"] = []string{""} }, "label"},
		{"two tokens in the record", func(r *rig) {
			rec, err := r.store.Get("ccy-a")
			r.must(err)

			rec.Args = []string{"--token", "alpha", "--token", "beta"}
			r.must(r.store.Write(rec))
		}, "--token"},
		{"another session uses the directory", func(r *rig) {
			r.must(r.store.Write(registry.Record{Name: "ccy-z", Dir: dirA, Launcher: "claude-yolo", Prefix: "ccy", Args: []string{"--token", "alpha"}}))
		}, "ccy-z"},
		{"no creation time", func(r *rig) { r.tmux["ccy-a"] = "notanumber:" + dirA }, "creation"},
	}

	for _, c := range cases {
		r := newRig(t)
		r.seat("ccy-a", dirA, "alpha", "beta")
		r.snapshot(dirA, 100)
		c.setup(r)

		res := r.run()
		if !strings.HasPrefix(res.line("ccy-a"), "ccy-a UNKNOWN ") || !strings.Contains(res.line("ccy-a"), c.why) {
			t.Errorf("%s: got %q", c.name, res.line("ccy-a"))
		}

		if len(r.killed) != 0 {
			t.Errorf("%s: an unknown session was ended", c.name)
		}
	}
}

// E22, E23: a declared session with no record whose pane shows its launcher exited, and no container,
// is declared again with a token, the record checked, a copy kept and the restore started.
func TestLostRecordIsRedeclared(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.declare(map[string]string{"ccy-a": dirA})
	r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-a")))
	r.panes["ccy-a"] = heldPane
	delete(r.containers, "ccy-session=ccy-a")
	r.onDeclare = func([]string) {
		r.must(r.store.Write(registry.Record{
			Name: "ccy-a", Dir: dirA, Launcher: "claude-yolo", Prefix: "ccy", Restore: true, Args: []string{"--token", "alpha", "--no-ssh"},
		}))
	}
	r.onRestore = func() { r.restoreOnto("alpha") }

	res := r.run("--dry-run")
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a WOULD-RECREATE ") || len(r.declares) != 0 {
		t.Fatalf("dry run: %+v %v", res, r.declares)
	}

	res = r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a RECREATED ") {
		t.Fatalf("got %+v", res)
	}

	want := []string{"declare", "--name", "ccy-a", "--fresh-if-no-conversation", dirA, "--", "--token", "alpha", "--no-ssh"}
	if len(r.declares) != 1 || !slices.Equal(r.declares[0], want) {
		t.Fatalf("declared %v, want %v", r.declares, want)
	}

	if !slices.Equal(r.killed, []string{"ccy-a"}) || len(r.restores) != 1 {
		t.Fatalf("killed %v restores %v", r.killed, r.restores)
	}
}

// E23: UNKNOWN when the declarations cannot be read, do not declare it, declare it not to run, or it has
// no conversation and no fresh mark; and a pane that is not a held launcher is not redeclared.
func TestLostRecordUnknown(t *testing.T) {
	cases := []struct {
		name  string
		setup func(r *rig)
	}{
		{"declarations unreadable", func(r *rig) { r.put(filepath.Join(r.base, "session-declarations.json"), "{") }},
		{"not declared", func(r *rig) { r.declare(map[string]string{"ccy-other": dirB}) }},
		{"declared not to run", func(r *rig) {
			r.put(filepath.Join(r.base, "session-declarations.json"),
				`{"schema": 1, "sessions": {"ccy-a": {"dir": "`+dirA+`", "running": false, "fresh_if_no_conversation": true, "args": []}}}`)
		}},
		{"no conversation and no fresh mark", func(r *rig) {
			r.put(filepath.Join(r.base, "session-declarations.json"),
				`{"schema": 1, "sessions": {"ccy-a": {"dir": "`+dirA+`", "running": true, "fresh_if_no_conversation": false, "args": []}}}`)
		}},
		{"the pane is a live session", func(r *rig) { r.declare(map[string]string{"ccy-a": dirA}); r.panes["ccy-a"] = readyPane }},
		{"a container runs", func(r *rig) {
			r.declare(map[string]string{"ccy-a": dirA})
			r.containers["ccy-session=ccy-a"] = []string{"alpha"}
		}},
	}

	for _, c := range cases {
		r := newRig(t)
		r.seat("ccy-a", dirA, "alpha", "beta")
		r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-a")))
		r.panes["ccy-a"] = heldPane
		delete(r.containers, "ccy-session=ccy-a")
		c.setup(r)

		res := r.run()
		if !strings.HasPrefix(res.line("ccy-a"), "ccy-a UNKNOWN ") || len(r.declares) != 0 || len(r.killed) != 0 {
			t.Errorf("%s: got %q declares %v killed %v", c.name, res.line("ccy-a"), r.declares, r.killed)
		}
	}
}

// E24: the exit status is the worst of 2, 6, 3, 1, 4, then 0.
func TestExitStatusIsTheWorst(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("ccy-b", dirB, "alpha", "gamma")
	r.snapshot(dirA, 100)
	r.snapshot(dirB, 100)
	r.setUsage(map[string]float64{"beta": 90})
	r.must(r.store.SetRestore("ccy-b", false))

	if res := r.run(); res.code != 3 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a NO-HEADROOM ") {
		t.Fatalf("refused beats no headroom: %+v", res)
	}

	r = newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.seat("ccy-b", dirB, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.snapshot(dirB, 100)
	r.must(r.store.SetRestore("ccy-b", false))
	r.onRestore = func() {}

	if res := r.run(); res.code != 6 {
		t.Fatalf("unconfirmed beats refused: %+v", res)
	}
}
