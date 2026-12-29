package ccylaunch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/procfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports scripts/test-ccy-restore-askpass.bash, the probe killed mid-ssh-add: its own RETURN trap
// never runs, so the launcher's guard (the EXIT trap it sets before the probe) must remove the
// passphrase copy and stop the private agent that holds the unlocked key. The same run without the
// guard shows the hazard is real, so the check can see it.

// probeKillCall runs the probe with an ssh-add that signals the launcher's own shell, as a TERM or
// HUP from outside would while the real one waits for a key. GUARD is replaced by the launcher's
// own trap line, or by nothing. What the dead shell leaves is read from outside.
const probeKillCall = restoreSourcing + `command_exists() { command -v "$1" &> /dev/null; }
export XDG_RUNTIME_DIR=$2
RESTORE_SSH_PASSPHRASE_FILE=$3
SSH_KEYS=("$4")
SSH_AGENT_SENTINEL=__agent__
ccy_agent_filter_forwards() { return 1; }
ccy_askpass_passphrase_discard() { :; }
ccy_agent_filter_stop() { :; }
INFO=$2/agent.info
ssh-add() {
    printf '%s %s\n' "$CCY_PROBE_AGENT_PID" "$SSH_AUTH_SOCK" >"$INFO"
    kill -s "$SIGNAL" "$$"
    sleep 5
    echo "the kill did not land"
}
GUARD
_probe_unlock_keys ccy
echo "the probe returned"
`

// agentAlive says whether the process still runs; one that has exited but not been reaped (a
// container may have no init to reap it) is not running.
func agentAlive(pid string) bool {
	stat, err := fs.ReadFile(procfs.Dir(""), pid+"/stat")
	if err != nil {
		return false
	}

	end := strings.LastIndex(string(stat), ") ")

	return end >= 0 && !strings.HasPrefix(string(stat)[end+2:], "Z")
}

func stagesLeft(t *testing.T, dir string) int {
	t.Helper()

	left, err := filepath.Glob(filepath.Join(dir, "ccy-askpass.*"))
	if err != nil {
		t.Fatal(err)
	}

	return len(left)
}

// killedRun is what a probe killed mid-ssh-add left: its agent's pid and socket, and what it printed.
type killedRun struct{ pid, sock, out string }

// killedProbe runs the probe killed by sig, with the launcher's own guard or without.
func killedProbe(t *testing.T, f askpassFixture, sig string, guarded bool) killedRun {
	t.Helper()

	key := lockedKey(t, f.world.scratch, "locked", askpassPassphrase)

	guard := ""
	if guarded {
		guard = "trap '_probe_agent_stop" + between(t, launcherText(t), "\ntrap '_probe_agent_stop", "' EXIT") + "' EXIT"
	}

	script := strings.Replace(probeKillCall, "GUARD\n", guard+"\n", 1)
	res := f.world.bashIn(script, f.world.environ("HOME="+f.world.scratch, "SIGNAL="+sig), f.world.lib, f.xdg, f.phrase, key)

	info, err := os.ReadFile(filepath.Join(f.xdg, "agent.info"))
	if err != nil {
		t.Fatalf("the probe never reached ssh-add: %v: %s%s", err, res.stdout, res.stderr)
	}

	fields := strings.Fields(string(info))
	if len(fields) != 2 {
		t.Fatalf("agent.info holds %q, want a pid and a socket", info)
	}

	return killedRun{pid: fields[0], sock: fields[1], out: res.stdout + res.stderr}
}

func TestTheLaunchersGuardCleansUpAProbeKilledMidSSHAdd(t *testing.T) {
	t.Parallel()

	for _, sig := range []string{"TERM", "HUP"} {
		t.Run("SIG"+sig, func(t *testing.T) {
			f := newAskpassFixture(t)

			run := killedProbe(t, f, sig, true)

			expectText(t, run.out, nil, []string{"the kill did not land", "the probe returned", askpassPassphrase})

			if got := stagesLeft(t, f.xdg); got != 0 {
				t.Errorf("%d passphrase copies left after SIG%s, want none", got, sig)
			}

			waitForTheSignalToLand(t, func() bool { return !agentAlive(run.pid) }, "the probe agent "+run.pid+" still runs holding the unlocked key")

			if _, err := os.Stat(run.sock); err == nil {
				t.Errorf("the agent's socket %s is still there", run.sock)
			}
		})
	}
}

func TestAProbeKilledWithoutTheGuardLeavesItsCopyAndItsAgent(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)

	run := killedProbe(t, f, "TERM", false)

	t.Cleanup(func() {
		pid, err := strconv.Atoi(run.pid)
		if err != nil {
			t.Error(err)

			return
		}

		proc, err := os.FindProcess(pid)
		if err != nil {
			t.Error(err)

			return
		}

		if err := proc.Kill(); err != nil {
			t.Logf("the unguarded probe agent %s was already gone: %v", run.pid, err)
		}
	})

	if got := stagesLeft(t, f.xdg); got != 1 {
		t.Errorf("%d passphrase copies left, want the one the guard exists to remove", got)
	}

	if !agentAlive(run.pid) {
		t.Errorf("the unguarded probe agent %s is gone: the hazard this guard answers is not shown", run.pid)
	}
}

// waitForTheSignalToLand polls a condition a bounded time: a signalled process takes a moment to go.
func waitForTheSignalToLand(t *testing.T, cond func() bool, failure string) {
	t.Helper()

	for polling := testbound.Polling(); polling(); {
		if cond() {
			return
		}

		time.Sleep(20 * time.Millisecond)
	}

	t.Error(failure)
}
