package sessions

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// stagesFake stands in for the real restore, set-going and verify: every session passes each
// stage unless a reason is set for it, and the sessions each stage was asked about are kept.
type stagesFake struct {
	failRestore, failGoing, failVerify map[string]string
	restored, going, verified          []string
}

func (f *stagesFake) answer(ids []string, failed map[string]string) []restartvm.Outcome {
	out := make([]restartvm.Outcome, len(ids))
	for i, id := range ids {
		out[i] = restartvm.Outcome{Session: id, OK: true}
		if why, bad := failed[id]; bad {
			out[i] = restartvm.Outcome{Session: id, Reason: why}
		}
	}
	return out
}

func (f *stagesFake) RestoreAll(_ context.Context, ids []string) []restartvm.Outcome {
	f.restored = append(f.restored, ids...)
	return f.answer(ids, f.failRestore)
}

func (f *stagesFake) SetGoing(_ context.Context, ids []string) []restartvm.Outcome {
	f.going = append(f.going, ids...)
	return f.answer(ids, f.failGoing)
}

func (f *stagesFake) Verify(_ context.Context, ids []string) []restartvm.Outcome {
	f.verified = append(f.verified, ids...)
	return f.answer(ids, f.failVerify)
}

// stateFileOf is where the restart's state is kept: beside the registry directory.
func stateFileOf(t *testing.T, h *harness) string {
	t.Helper()
	dir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(dir), "restart-vm-state.json")
}

// putState writes a state file for the named sessions, each compacted, as a --no-reboot run does.
func putState(t *testing.T, h *harness, names ...string) {
	t.Helper()
	rows := make([]restartvm.Row, len(names))
	for i, n := range names {
		rows[i] = restartvm.Row{Session: n, Kind: restartvm.Container, Compacted: true}
	}
	data, err := restartvm.EncodeState(rows)
	if err != nil {
		t.Fatal(err)
	}
	writeStateBytes(t, h, data)
}

// writeStateBytes puts bytes at the state file's path, making its directory as a host has it.
func writeStateBytes(t *testing.T, h *harness, data []byte) {
	t.Helper()
	path := stateFileOf(t, h)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := rootfs.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// postRig is a harness with fake stages and a state file for the named sessions.
func postRig(t *testing.T, names ...string) (*harness, *stagesFake) {
	t.Helper()
	h := newHarness(t)
	fake := &stagesFake{}
	h.app.Stages = fake
	putState(t, h, names...)
	return h, fake
}

// A --no-reboot run that passes the barrier keeps the state the post-boot half needs, as 0600.
func TestRestartVMNoRebootKeepsTheStateForThePostBootHalf(t *testing.T) {
	h, fake := restartRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/b")
	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitOK, h)
	if fake.calls != 1 {
		t.Fatalf("compaction asked %d times, want once for both sessions", fake.calls)
	}
	data, err := rootfs.ReadFile(stateFileOf(t, h))
	if err != nil {
		t.Fatalf("no state file after a passed barrier: %v", err)
	}
	rows, err := restartvm.DecodeState(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Session != "ccy-a" || !rows[0].Compacted || rows[1].Session != "ccy-b" {
		t.Fatalf("state rows = %+v", rows)
	}
	info, err := rootfs.Stat(stateFileOf(t, h))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state file mode %v, want 0600", info.Mode().Perm())
	}
}

// A barrier that failed keeps no state: the reboot was not reached, so nothing is to be resumed.
func TestRestartVMNoRebootKeepsNoStateWhenASessionDidNotCompact(t *testing.T) {
	h, fake := restartRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	fake.answers["ccy-a"] = sessclose.Result{Outcome: sessclose.Unfinished, Note: "it was still in a turn"}
	exitCodeIs(t, h.run("restart-vm", "--no-reboot"), term.ExitFailure, h)
	if _, err := rootfs.Stat(stateFileOf(t, h)); err == nil {
		t.Fatal("a failed barrier left a state file")
	}
}

// Every stage passing for every session is a full table and exit 0.
func TestRestartVMPostBootFinishesTheTableAndExitsZero(t *testing.T) {
	h, fake := postRig(t, "ccy-a", "ccy-b")
	exitCodeIs(t, h.run("restart-vm", "--post-boot"), term.ExitOK, h)
	contains(t, "table", h.stdout(), "SESSION", "ccy-a", "ccy-b", "yes")
	if len(fake.restored) != 2 || len(fake.going) != 2 || len(fake.verified) != 2 {
		t.Fatalf("stages saw restore %v, going %v, verify %v", fake.restored, fake.going, fake.verified)
	}
}

// One session failing a stage is named with the stage and reason, and the exit is 1.
func TestRestartVMPostBootNamesTheStageThatFailedASession(t *testing.T) {
	h, fake := postRig(t, "ccy-a", "ccy-b")
	fake.failVerify = map[string]string{"ccy-b": "its conversation did not resume"}
	exitCodeIs(t, h.run("restart-vm", "--post-boot"), term.ExitFailure, h)
	contains(t, "table", h.stdout(), "verify: its conversation did not resume")
	contains(t, "said", h.stderr(), "did not get all the way")
}

// With no state there is no restart in progress: said plainly, and not a failure.
func TestRestartVMPostBootWithNoStateSaysNothingIsInProgress(t *testing.T) {
	h := newHarness(t)
	h.app.Stages = &stagesFake{}
	exitCodeIs(t, h.run("restart-vm", "--post-boot"), term.ExitOK, h)
	contains(t, "said", h.stderr(), "No restart is in progress")
}

// A damaged state file is refused and named, never guessed at.
func TestRestartVMPostBootRefusesADamagedStateFile(t *testing.T) {
	h := newHarness(t)
	h.app.Stages = &stagesFake{}
	writeStateBytes(t, h, []byte("not json"))
	exitCodeIs(t, h.run("restart-vm", "--post-boot"), term.ExitFailure, h)
	contains(t, "said", h.stderr(), "state file")
}

// The modes are one at a time.
func TestRestartVMPostBootIsNotGivenWithAnotherMode(t *testing.T) {
	h := newHarness(t)
	exitCodeIs(t, h.run("restart-vm", "--post-boot", "--no-reboot"), term.ExitUsage, h)
	contains(t, "usage", h.stderr(), "one of")
}
