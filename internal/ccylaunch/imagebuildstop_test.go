package ccylaunch

import (
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// Ports the `ccy --build-lock` layer of scripts/test-ccy-image-build-lock.bash of fedora-desktop, run
// on a real build: the Go front reads the record a real launch wrote under the real lock and stops that
// launch's process and its children. The reading and the signals with a fake /proc are in
// buildlock_test.go; here the holder is a bash launch and the lock a kernel flock.

// killProcess is SIGKILL to the process: no cleanup runs, so its record is left in the lock.
func killProcess(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

// aBuildIsRunning is a forced rebuild that takes thirty seconds, begun and recorded.
func aBuildIsRunning(t *testing.T) (*iblWorld, *iblLaunch, int) {
	t.Helper()

	w := newIblWorld(t)
	holder := w.start("base.bash", []string{"TEST_BUILD_SLEEP=30"}, "force")

	w.waitFor(holder, filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	return w, holder, w.holderPID()
}

func TestImageBuildLockTheFrontSaysNoBuildIsRunningWhenNoneIs(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	code, out := w.buildLock("")

	if code != 0 || !strings.Contains(out, "No image build is running.") {
		t.Errorf("exit %d, said %q", code, out)
	}
}

func TestImageBuildLockTheFrontNamesTheLiveHolderAndLeavesItOnNo(t *testing.T) {
	t.Parallel()

	w, holder, victim := aBuildIsRunning(t)
	code, out := w.buildLock("n\n")
	want := newWant(t)
	ok := newWantTrue(t)

	want("exit code", "0", strconv.Itoa(code))
	ok("it names the holder: "+out, strings.Contains(out, "claude-yolo:latest is being built by process "+strconv.Itoa(victim)))
	ok("it leaves it: "+out, strings.Contains(out, "Nothing was stopped."))
	want("the build still runs", "false", strconv.FormatBool(holder.ended()))
	want("the process is alive", "true", strconv.FormatBool(alive(victim)))
}

func TestImageBuildLockTheFrontStopsARealBuildOnYesFreesTheLockAndTheStoppedLaunchFails(t *testing.T) {
	t.Parallel()

	w, holder, victim := aBuildIsRunning(t)
	code, out := w.buildLock("y\n")
	want := newWant(t)

	want("exit code", "0", strconv.Itoa(code))

	if !strings.Contains(out, "The build of claude-yolo:latest by process "+strconv.Itoa(victim)+" was stopped.") {
		t.Errorf("the front did not say the build was stopped: %q", out)
	}

	waitUntil(t, "the stopped launch to end", holder.ended)

	// A launch killed by the signal has no exit status of its own, so Go reports -1; either way it failed.
	want("the stopped launch failed", "true", strconv.FormatBool(holder.code != 0))
	want("the lock is free", "true", strconv.FormatBool(w.lockFree()))
}

func TestImageBuildLockTheFrontNamesTheRecordOfAKilledHolderStaleAndIgnoresIt(t *testing.T) {
	t.Parallel()

	w, holder, victim := aBuildIsRunning(t)

	if err := killProcess(victim); err != nil {
		t.Fatal(err)
	}

	waitUntil(t, "the killed launch to end", holder.ended)

	code, out := w.buildLock("")
	want := newWant(t)

	want("exit code", "0", strconv.Itoa(code))
	want("the record is stale, by its own pid", "true", strconv.FormatBool(strings.Contains(out, "the record of process "+strconv.Itoa(victim)+" is stale")))
	want("and ignored", "true", strconv.FormatBool(strings.Contains(out, "No image build is running.")))
}
