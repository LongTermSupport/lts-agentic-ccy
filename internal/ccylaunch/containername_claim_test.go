package ccylaunch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const (
	claimBuildTimeout = 10 * time.Minute
	claimRunTimeout   = time.Minute
	launcherNoClaim   = 91
)

// claimEngine is podman and docker as the launch sees them: containers are directories in
// $TEST_STATE/containers. ps lists them after $TEST_PS_SLEEP seconds, or fails when
// $TEST_STATE/ps-fails exists; create --name N makes N with mkdir, which refuses a name already
// made, and then fails with the engine's message and status.
const claimEngine = `#!/usr/bin/env bash
set -euo pipefail
printf '%s %s\n' "$(basename "$0")" "$*" >>"$TEST_STATE/calls.log"
case "$1" in
ps)
    [ ! -e "$TEST_STATE/ps-fails" ] || { echo "Error: the engine is down" >&2; exit 125; }
    sleep "${TEST_PS_SLEEP:-0}"
    ls -1 "$TEST_STATE/containers" ;;
create)
    name="$3"
    if ! mkdir "$TEST_STATE/containers/$name" 2>>"$TEST_STATE/mkdir.err"; then
        echo "Error: creating container storage: the container name \"$name\" is already in use by 0123abcd. You have to remove that container to be able to reuse that name: that name is already in use" >&2
        exit 125
    fi ;;
*) echo "fake engine: unexpected call: $*" >&2; exit 97 ;;
esac
`

// launchScript is one launch: choose the name as the launcher does, then create the container
// (its message goes to create.err). The launcher's process lives on for $2 seconds after creating,
// as a session's would. Each launch is its own bash process, as real launches are: the claim
// belongs to the launcher's process, and the background subshells of one shell would share it.
const launchScript = `source "$CCY_LIB/common.bash" || exit 90
name=$(get_next_container_name "$1" yolo) || exit 91
if podman create --name "$name" 2>>"$TEST_STATE/create.err"; then echo "$name"; else echo "create-failed $name"; fi
sleep "${2:-0}"
`

// relaunchScript is a relaunch: the restart path execs the launcher again in the same process, so
// one process chooses twice.
const relaunchScript = `source "$CCY_LIB/common.bash" || exit 90
a=$(get_next_container_name proj yolo) || exit 91
b=$(get_next_container_name proj yolo) || exit 92
echo "$a $b"
`

// claimWorld is a fake engine and the real ccy-teams, built as the parity suites build it, over a
// directory of the test's own.
type claimWorld struct {
	t     *testing.T
	state string
	env   []string
}

func newClaimWorld(t *testing.T) *claimWorld {
	t.Helper()

	root := modroot.Dir(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	state := filepath.Join(dir, "state")
	run := filepath.Join(dir, "run")

	for _, d := range []string{bin, filepath.Join(state, "containers"), run} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), claimBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-tags", "ccyteamstest", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(bin, "ccy-teams"), "./cmd/ccy-teams")
	build.Dir = root

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ccy-teams: %v\n%s", err, raw)
	}

	for _, name := range []string{"podman", "docker"} {
		if err := rootfs.WriteFile(filepath.Join(bin, name), []byte(claimEngine), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// The command reads the checkout from the record the play writes; the tagged build reads this one.
	checkout := filepath.Join(dir, "checkout")
	if err := os.WriteFile(checkout, []byte(root+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return &claimWorld{t: t, state: state, env: append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TEST_STATE="+state,
		"XDG_RUNTIME_DIR="+run,
		"CCY_LIB="+filepath.Join(launcherDir(t), "lib"),
		"CCY_TEST_CHECKOUT_FILE="+checkout,
		"GIT_CEILING_DIRECTORIES="+dir,
	)}
}

// container makes name an existing container of the fake engine.
func (w *claimWorld) container(name string) {
	w.t.Helper()

	if err := os.Mkdir(filepath.Join(w.state, "containers", name), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

// run is script as one bash process over args, with extra environment entries after the world's.
func (w *claimWorld) run(script string, extra []string, args ...string) (stdout string, code int, stderr string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), claimRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(slices.Clone(w.env), extra...)

	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		code = exit.ExitCode()
	}

	return strings.TrimSpace(out.String()), code, errOut.String()
}

// launch is one launch of project that stays alive for hold seconds after creating.
func (w *claimWorld) launch(extra []string, project, hold string) string {
	w.t.Helper()

	out, code, errText := w.run(launchScript, extra, project, hold)
	if code != 0 {
		w.t.Fatalf("launch of %s ended %d: %s", project, code, errText)
	}

	return out
}

// launchTogether is n launches of project started at once, their names sorted.
func (w *claimWorld) launchTogether(n int, project, hold string) []string {
	w.t.Helper()

	names := make([]string, n)

	var wg sync.WaitGroup

	for i := range names {
		wg.Go(func() { names[i] = w.launch([]string{"TEST_PS_SLEEP=0.5"}, project, hold) })
	}

	wg.Wait()
	slices.Sort(names)

	return names
}

// Two launches started at the same moment in one project both listed the containers, both found
// the same lowest free suffix, and the second failed at the engine's create (exit 125). The name
// is chosen long before the engine creates the container, so the choice has to be a claim: a
// second launcher must not be handed a name the first holds until the first's process has ended.
// Ports scripts/test-ccy-container-name.bash of fedora-desktop.
func TestTwoLaunchesAtOnceInOneProjectChooseDifferentNames(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)
	w.container("proj_yolo")

	if got := w.launchTogether(2, "proj", "2"); !slices.Equal(got, []string{"proj_yolo_1", "proj_yolo_2"}) {
		t.Fatalf("both created as _1 and _2, got %q", got)
	}
}

func TestFourLaunchesAtOnceAllStart(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)

	want := []string{"proj_yolo", "proj_yolo_1", "proj_yolo_2", "proj_yolo_3"}
	if got := w.launchTogether(4, "proj", "2"); !slices.Equal(got, want) {
		t.Fatalf("four distinct names, none refused: got %q, want %q", got, want)
	}
}

func TestANameIsFreeAgainOnceItsLauncherHasGoneAndItsContainerWithIt(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)

	if got := w.launch(nil, "proj", "0"); got != "proj_yolo" {
		t.Fatalf("the first launch takes the base name, got %q", got)
	}

	if err := os.Remove(filepath.Join(w.state, "containers", "proj_yolo")); err != nil {
		t.Fatal(err)
	}

	if got := w.launch(nil, "proj", "0"); got != "proj_yolo" {
		t.Fatalf("the next launch gets the name back, got %q", got)
	}
}

func TestAnExistingContainerKeepsItsNameTakenWithNoLauncher(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)
	w.container("proj_yolo")
	w.container("proj_yolo_1")

	if got := w.launch(nil, "proj", "0"); got != "proj_yolo_2" {
		t.Fatalf("the lowest free suffix is _2, got %q", got)
	}
}

func TestARelaunchByExecGetsItsOwnClaimBack(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)

	out, code, errText := w.run(relaunchScript, nil)
	if code != 0 || out != "proj_yolo proj_yolo" {
		t.Fatalf("the same name both times: got %q (exit %d) %s", out, code, errText)
	}
}

func TestAnotherProjectIsNotAffected(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)

	held := make(chan string, 1)

	go func() { held <- w.launch(nil, "proj", "2") }()

	// The other project's launch needs no wait on the first: it takes its own base name
	// whether or not the first has claimed yet.
	if got := w.launch(nil, "other", "0"); got != "other_yolo" {
		t.Fatalf("the other project takes its base name, got %q", got)
	}

	<-held
}

func TestDockerSessionsUseTheSameClaim(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)
	w.container("proj_yolo")

	if got := w.launch([]string{"CCY_CONTAINER_ENGINE=docker"}, "proj", "0"); got != "proj_yolo_1" {
		t.Fatalf("docker asked, next free name is _1, got %q", got)
	}

	calls, err := os.ReadFile(filepath.Join(w.state, "calls.log"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(string(calls), "docker ps -a --format {{.Names}}\n") {
		t.Fatalf("the first call of the engine was %q, want docker's ps", calls)
	}
}

func TestTheClaimFailsLoudly(t *testing.T) {
	t.Parallel()

	w := newClaimWorld(t)

	if err := os.WriteFile(filepath.Join(w.state, "ps-fails"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, code, errText := w.run(launchScript, nil, "proj", "0"); code != launcherNoClaim || !strings.Contains(errText, "the engine is down") {
		t.Fatalf("an engine that cannot list containers stops the launch and says why: exit %d, %q", code, errText)
	}

	if err := os.Remove(filepath.Join(w.state, "ps-fails")); err != nil {
		t.Fatal(err)
	}

	if _, code, errText := w.run(launchScript, []string{"XDG_RUNTIME_DIR="}, "proj", "0"); code != launcherNoClaim || !strings.Contains(errText, "XDG_RUNTIME_DIR") {
		t.Fatalf("no runtime directory stops the launch and says why: exit %d, %q", code, errText)
	}
}
