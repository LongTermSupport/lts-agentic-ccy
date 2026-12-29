package ccylaunch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/flock"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports the lock and waiter layer of scripts/test-ccy-image-build-lock.bash of fedora-desktop: two
// launches at once, what the waiter says, the record the holder writes, a holder that dies, a child that
// outlives a build, a link where the lock directory should be. Each launch is its own bash process
// running the real lib/image-build-lock.bash, lib/image-build.bash and lib/image-build-prune.bash
// against a fake engine and the real container-images command, with a real flock.

// iblSlowBuild is the pause of a fake build, in seconds: long enough for a second launch to find the
// lock held.
const iblSlowBuild = "TEST_BUILD_SLEEP=2"

type iblRace struct {
	w    *iblWorld
	a, b *iblLaunch
}

// raceForTheMissingImage is two base launches at once with nothing built.
func raceForTheMissingImage(t *testing.T) iblRace {
	t.Helper()

	w := newIblWorld(t)
	a, b := w.race("base.bash", []string{iblSlowBuild})

	if a.code != 0 || b.code != 0 {
		t.Fatalf("the launches exited %d and %d:\n%s\n%s", a.code, b.code, a.stderr(), b.stderr())
	}

	return iblRace{w: w, a: a, b: b}
}

func TestImageBuildLockTwoLaunchesAtOnceBuildTheMissingImageOnce(t *testing.T) {
	t.Parallel()

	r := raceForTheMissingImage(t)
	want := newWant(t)

	// build_container_with_hash builds the base stage and then the full image: two builds, one launch.
	want("builds", "2", strconv.Itoa(len(r.w.builds())))
	want("launches that built", "1", strconv.Itoa(r.w.builders()))
	want("images the two launches ended on", "1", strconv.Itoa(distinct(r.a, r.b)))
}

func TestImageBuildLockTheWaiterSaysWhoseBuildItWaitsForAndHowToStopIt(t *testing.T) {
	t.Parallel()

	r := raceForTheMissingImage(t)
	ok := newWantTrue(t)
	said := r.a.stderr() + r.b.stderr()

	for _, fragment := range []string{
		"to finish building claude-yolo:latest",
		"ccy --build-lock",
		"claude-yolo:latest was built while this launch waited; using it.",
	} {
		ok("the waiter said "+fragment, strings.Contains(said, fragment))
	}

	for _, l := range []*iblLaunch{r.a, r.b} {
		ok("the launch ends on its result: "+l.stdout(), strings.HasPrefix(lastLine(l.stdout()), "ready "))
		ok("no waiting message on stdout: "+l.stdout(), !strings.Contains(l.stdout(), "waiting") && !strings.Contains(l.stdout(), "ccy --build-lock"))
	}
}

func TestImageBuildLockTheRecordIsEmptiedAndTheLockIsPrivate(t *testing.T) {
	t.Parallel()

	r := raceForTheMissingImage(t)
	want := newWant(t)

	want("the record's bytes once the build is done", "0", strconv.FormatInt(r.w.recordSize(), 10))

	for name, path := range map[string]string{"directory": filepath.Dir(r.w.lock), "file": r.w.lock} {
		info, err := rootfs.Stat(path)
		if err != nil {
			t.Fatal(err)
		}

		wanted := map[string]string{"directory": "-rwx------", "file": "-rw-------"}[name]
		want("the lock "+name+"'s mode", wanted, info.Mode().Perm().String())
	}
}

func TestImageBuildLockALaunchThatFindsTheImageCurrentBuildsNothingAndWaitsForNothing(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	want("the first launch", "0", strconv.Itoa(w.launch("base.bash", nil).code))
	want("its builds", "2", strconv.Itoa(len(w.builds())))

	second := w.launch("base.bash", nil)

	want("the second launch", "0", strconv.Itoa(second.code))
	want("builds after it", "2", strconv.Itoa(len(w.builds())))
	want("what it said about waiting", "false", strconv.FormatBool(strings.Contains(second.stderr(), "waiting")))
	want("its image", "1", strconv.Itoa(distinct(second)))
}

func TestImageBuildLockAForcedRebuildWaitsForTheBuildBeforeItThenBuildsItsOwn(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	first := w.start("base.bash", []string{iblSlowBuild}, "force")

	w.waitFor(first, filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	second := w.launch("base.bash", []string{iblSlowBuild}, "force")

	want("the first launch", "0", strconv.Itoa(first.wait()))
	want("the second launch", "0", strconv.Itoa(second.code))
	// An explicit --rebuild asks for a build of its own: the check is false, so it builds even after waiting.
	want("builds, two whole ones one after the other", "4", strconv.Itoa(len(w.builds())))
	want("launches that built", "2", strconv.Itoa(w.builders()))

	if !strings.Contains(second.stderr(), "to finish building claude-yolo:latest") {
		t.Errorf("the second launch did not say it waited: %q", second.stderr())
	}
}

func TestImageBuildLockBuildsOfDifferentImagesDoNotWaitForEachOther(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	base := w.start("base.bash", []string{"TEST_BUILD_SLEEP=3"})

	w.waitFor(base, filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	project := w.launch("project.bash", []string{"TEST_BUILD_SLEEP=0"})

	want("the project build", "0", strconv.Itoa(project.code))
	want("the base build is still running", "false", strconv.FormatBool(base.ended()))
	want("what the project launch said about waiting", "false", strconv.FormatBool(strings.Contains(project.stderr(), "waiting")))
	want("the base build", "0", strconv.Itoa(base.wait()))
}

func TestImageBuildLockAChildTheBuildLeavesBehindDoesNotHoldTheLock(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	build := w.launch("base.bash", []string{"TEST_BUILD_LINGER=1", "TEST_BUILD_SLEEP=0"}, "force")

	want("the build", "0", strconv.Itoa(build.code))
	want("its child still runs", "true", strconv.FormatBool(alive(pidIn(t, filepath.Join(w.state, "linger.pid")))))
	want("the lock is free", "true", strconv.FormatBool(w.lockFree()))
}

func TestImageBuildLockAFailedBuildFailsTheLaunchFreesTheLockAndEmptiesTheRecord(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	w.writeFile(filepath.Join(w.state, "build-fails"), "")

	failed := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"})

	want("the launch", "1", strconv.Itoa(failed.code))
	want("the lock is free", "true", strconv.FormatBool(w.lockFree()))
	want("the record's bytes", "0", strconv.FormatInt(w.recordSize(), 10))
}

// theHolderRecord is a build running: the base build of a launch that takes thirty seconds, until its
// process group is ended with the test.
func theHolderRecord(t *testing.T) (*iblWorld, *iblLaunch, int) {
	t.Helper()

	w := newIblWorld(t)
	holder := w.start("base.bash", []string{"TEST_BUILD_SLEEP=30"})

	w.waitFor(holder, filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	return w, holder, w.holderPID()
}

func TestImageBuildLockTheLiveRecordIsHolderPidStartEpochImage(t *testing.T) {
	t.Parallel()

	w, holder, victim := theHolderRecord(t)

	// The record's readers are the plan library and ccy --build-lock: the second field is the build's
	// start epoch, the third the image the lock is keyed by. A writer that wrote a process start time or
	// the lock file's name would pass every other test while a reader said "no build" during a build.
	record := regexp.MustCompile("^" + strconv.Itoa(victim) + ` [0-9]{9,} claude-yolo:latest\n$`)

	if !record.MatchString(fileText(t, w.lock)) {
		t.Errorf("the live record is %q, not <holder pid> <start epoch> <image>", fileText(t, w.lock))
	}

	if victim != holder.pid {
		t.Errorf("the record names process %d, the launch is process %d", victim, holder.pid)
	}
}

func TestImageBuildLockAHolderKilledMidBuildLeavesTheWaiterToBuildTheImageItself(t *testing.T) {
	t.Parallel()

	w, _, victim := theHolderRecord(t)
	want := newWant(t)
	waiter := w.start("base.bash", []string{"TEST_BUILD_SLEEP=0"})

	w.waitFor(waiter, waiter.errPath, "process "+strconv.Itoa(victim)+" to finish building claude-yolo:latest")

	if err := syscall.Kill(victim, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}

	want("the waiter", "0", strconv.Itoa(waiter.wait()))
	want("builds of claude-yolo:latest", "1", strconv.Itoa(w.buildsOf("build claude-yolo:latest by")))
	want("the waiter uses the image it built", "ready "+w.imageField("latest", 0)+"\n", lastLine(waiter.stdout()))
}

// lastLine is the text's last line with its newline.
func lastLine(text string) string {
	trimmed := strings.TrimRight(text, "\n")

	return trimmed[strings.LastIndex(trimmed, "\n")+1:] + "\n"
}

func TestImageBuildLockARecordWhoseProcessHasGoneIsNamedStaleByTheWaiterAndIgnored(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	gone := exec.CommandContext(t.Context(), "true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Dir(w.lock), 0o700); err != nil {
		t.Fatal(err)
	}

	w.writeFile(w.lock, strconv.Itoa(gone.Process.Pid)+" 1 1 claude-yolo:latest\n")

	// Another launch's build holds the lock, so the waiter reads the record of the process that has gone.
	held, err := rootfs.OpenFile(w.lock, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := flock.Take(held, syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}

	waiter := w.start("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force")
	stale := "process " + strconv.Itoa(gone.Process.Pid) + ", which has gone: that record is stale and is ignored"

	w.waitFor(waiter, waiter.errPath, stale)

	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}

	want("the waiter", "0", strconv.Itoa(waiter.wait()))
	want("builds", "2", strconv.Itoa(len(w.builds())))
}

func TestImageBuildLockRefusesADirectoryThatIsNotTheUsersOwn(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	elsewhere := filepath.Join(w.scratch, "elsewhere")

	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(w.run, "ccy"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(elsewhere, filepath.Join(w.run, "ccy", "image-builds")); err != nil {
		t.Fatal(err)
	}

	refused := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force")

	want("the launch", "1", strconv.Itoa(refused.code))
	want("builds", "0", strconv.Itoa(len(w.builds())))
	want("the lock it names", "true", strconv.FormatBool(strings.Contains(refused.stderr(), "image build lock "+w.lock)))
	want("what the link now holds", "0", fmt.Sprint(dirEntries(t, elsewhere)))
}

func dirEntries(t *testing.T, dir string) int {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	return len(entries)
}
