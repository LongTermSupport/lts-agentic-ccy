package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports the launcher layer of scripts/test-ccy-teams.bash of fedora-desktop: the real launcher, laid
// out as the install lays it (the Go front as claude-yolo, the launcher beside it as claude-yolo.bash,
// and its lib/), refuses a bad --teams before anything runs. The engine and the SSH tools record every
// call and refuse it, so a launch that reaches one is seen; agent-bus and ccy-teams are the same fakes
// the seats layer uses.

const launcherFakeTool = `#!/usr/bin/env bash
printf '%s %s\n' "$(basename "$0")" "$*" >>"$FAKE_TOOLS_LOG"
exit 1
`

// headlessNeedsPrompt is what a launch that got past every check on --teams says next: the first
// check after the parsing, so it is proof the launch went on.
const headlessNeedsPrompt = "--headless flag requires --prompt"

// How a case sees the fakes: with agent-bus installed, with ccy-teams alone, or with neither.
type busKind int

const (
	withBus busKind = iota
	teamsOnly
	noBus
)

type launcherWorld struct {
	*seatsWorld
	home, installed, busOnly, tools, toolsLog string
	rc                                        int
	stderr                                    string
}

func newLauncherWorld(t *testing.T) *launcherWorld {
	t.Helper()

	w := &launcherWorld{seatsWorld: newSeatsWorld(t)}
	w.home = filepath.Join(w.scratch, "home")
	w.installed = filepath.Join(w.scratch, "installed")
	w.busOnly = filepath.Join(w.scratch, "bus-only-bin")
	w.tools = filepath.Join(w.scratch, "tool-bin")
	w.toolsLog = filepath.Join(w.scratch, "tools.log")

	for _, dir := range []string{
		filepath.Join(w.home, ".config", "systemd", "user"), w.installed, w.busOnly, w.tools,
		filepath.Join(w.project, ".claude", "ccy", "pingbus", "seats", "team-a", "dev1"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// The launcher refuses to run without the agents slice's unit, as the play installs it.
	if err := rootfs.WriteFile(filepath.Join(w.home, ".config", "systemd", "user", "agents.slice"), []byte("[Slice]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	w.install(w.busOnly, "agent-bus", seatsFakeAgentBus)
	w.install(w.busOnly, "ccy-teams", seatsFakeCcyTeams)

	for _, tool := range []string{"podman", "ssh", "ssh-add"} {
		w.install(w.tools, tool, launcherFakeTool)
	}

	w.layOut()
	w.gitInit()

	return w
}

// layOut installs the launcher as play-claude-yolo.yml does: the Go front built from this checkout as
// claude-yolo, the launcher beside it as claude-yolo.bash, and lib/. Run by its source path the
// launcher's sibling claude-yolo would be itself, which it refuses to ask its first question.
func (w *launcherWorld) layOut() {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(w.installed, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(w.t)

	if raw, err := build.CombinedOutput(); err != nil {
		w.t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	launcher := filepath.Join(w.handoffWorld.lib, "claude-yolo")
	copyFile(w.t, launcher, filepath.Join(w.installed, "claude-yolo.bash"), 0o700)

	libs := filepath.Join(w.handoffWorld.lib, "lib")

	err := filepath.WalkDir(libs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, relErr := filepath.Rel(libs, path)
		if relErr != nil {
			return relErr
		}

		target := filepath.Join(w.installed, "lib", rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}

		copyFile(w.t, path, target, 0o700)

		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
}

func copyFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()

	raw, err := rootfs.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(to, raw, mode); err != nil {
		t.Fatal(err)
	}
}

func (w *launcherWorld) gitInit() {
	w.t.Helper()

	cmd := exec.CommandContext(w.t.Context(), "git", "-C", w.project, "init", "-q")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("git init: %v\n%s", err, raw)
	}
}

// ccy runs the installed launcher in the project with args and kind of fakes, on a closed stdin, and
// keeps its exit code (124 if it ran past the timeout, as a launch that asks itself would) and its
// stderr. Extra environment goes on top.
func (w *launcherWorld) ccy(kind busKind, extra []string, args ...string) {
	w.t.Helper()

	path := w.tools + ":/usr/bin:/bin"

	switch kind {
	case withBus:
		path = w.busOnly + ":" + path
	case teamsOnly:
		path = w.teamsOnly + ":" + path
	case noBus:
	}

	for _, file := range []string{w.log, w.toolsLog} {
		if err := rootfs.WriteFile(file, nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.installed, "claude-yolo.bash")}, args...)...)
	cmd.Dir = w.project
	cmd.Env = append([]string{
		"HOME=" + w.home, "PATH=" + path, "CCY_CONTAINER_ENGINE=podman", "TERM=dumb", "XDG_RUNTIME_DIR=" + w.runtime,
		"XDG_CONFIG_HOME=" + filepath.Join(w.home, ".config"), "CCY_MEMORY_MAX=4g",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"FAKE_BUS_LOG=" + w.log, "FAKE_TOOLS_LOG=" + w.toolsLog,
	}, extra...)

	var errOut bytes.Buffer

	cmd.Stderr = &errOut
	w.rc = 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError

		switch {
		case ctx.Err() != nil:
			w.rc = 124
		case errors.As(err, &exit):
			w.rc = exit.ExitCode()
		default:
			w.t.Fatalf("bash did not run: %v", err)
		}
	}

	w.stderr = errOut.String()
}

// says is whether the launcher's stderr holds fragment.
func (w *launcherWorld) says(fragment string) bool {
	return strings.Contains(w.stderr, fragment)
}

// sessionToolsUsed is whether the launch reached the engine or SSH.
func (w *launcherWorld) sessionToolsUsed() bool {
	w.t.Helper()

	for _, line := range strings.Split(fileText(w.t, w.toolsLog), "\n") {
		if strings.HasPrefix(line, "podman run") || strings.HasPrefix(line, "ssh") {
			return true
		}
	}

	return false
}

// refused wants the launch to have exited code, said fragment, and run no session tool.
func (w *launcherWorld) refused(name string, code int, fragment string) {
	w.t.Helper()

	w.want(name+": exit code", strconv.Itoa(code), strconv.Itoa(w.rc))

	if fragment != "" && !w.says(fragment) {
		w.t.Errorf("%s: stderr %q does not say %q", name, w.stderr, fragment)
	}

	if w.sessionToolsUsed() {
		w.t.Errorf("%s: the launch reached the engine or SSH: %q", name, fileText(w.t, w.toolsLog))
	}
}

func TestLauncherIsTheInstalledOneBesideTheGoFront(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	front, launcher := filepath.Join(w.installed, "claude-yolo"), filepath.Join(w.installed, "claude-yolo.bash")

	frontInfo, err := os.Stat(front)
	if err != nil {
		t.Fatal(err)
	}

	launcherInfo, err := os.Stat(launcher)
	if err != nil {
		t.Fatal(err)
	}

	if os.SameFile(frontInfo, launcherInfo) {
		t.Error("the installed launcher's sibling claude-yolo is the launcher itself, not the front")
	}

	w.ccy(noBus, nil, "--headless")
	w.want("a plain launch needs no agent-bus installed", "true", boolText(w.says(headlessNeedsPrompt)))
}

func boolText(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

func TestLauncherABareTeamsFlagWithNobodyToChooseIsRefused(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	// A bare --teams is answered by ccy-teams choose-teams, on a terminal. With nobody to ask the empty
	// list is refused by agent-bus seat check (64), and ccy-teams is not asked.
	for _, bare := range [][]string{
		{"--headless", "--teams"},
		{"--teams", "--headless"},
		{"--teams=", "--headless"},
		{"--headless", "--teams", "--prompt", "go"},
	} {
		name := "bare '" + strings.Join(bare, " ") + "', nobody to choose"

		w.ccy(withBus, nil, bare...)
		w.refused(name, 64, "needs a terminal: run it at a terminal, or name the team, --teams <team>")
		w.want(name+": only the check ran, on the empty list, and no chooser", "seat check  --resolved", w.calls())
	}

	w.ccy(withBus, []string{"FAKE_CHOOSE_TEAMS_RC=1"}, "--teams", "dev1@team-a", "--headless")

	if strings.Contains(fileText(t, w.log), "choose-teams") {
		t.Errorf("an explicit --teams asked ccy-teams to choose: %q", fileText(t, w.log))
	}
}

func TestLauncherTeamsGivenTwiceIsRefusedBeforeAnythingRuns(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	w.ccy(withBus, nil, "--teams", "dev1@team-a", "--teams", "qa2@team-b", "--headless")
	w.refused("--teams given twice", 64, "once")
	w.want("  nothing ran: no agent-bus call", "none", w.calls())

	w.ccy(withBus, nil, "--teams=dev1@team-a", "--teams", "qa2@team-b", "--headless")
	w.refused("--teams= then --teams", 64, "")

	// What the shell hands ccy for an unquoted `--teams dev1@dev-team, qa2@other-team`.
	w.ccy(withBus, nil, "--headless", "--prompt", "go", "--teams", "dev1@dev-team,", "qa2@other-team")
	w.refused("the unquoted-space form", 64, "empty item")
}

func TestLauncherTheSeatChecksExitCodeIsTheLaunchs(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	w.ccy(withBus, []string{"FAKE_CHECK_RC=64"}, "--teams", "dev1@t,dev2@t", "--headless")
	w.refused("seat check's 64", 64, "")
	w.want("  agent-bus was asked to check the list, nothing else", "seat check dev1@t,dev2@t --resolved", w.calls())

	w.ccy(withBus, []string{"FAKE_CHECK_RC=78"}, "--teams", "dev1@elsewhere", "--headless")
	w.refused("seat check's 78 (a team not running here)", 78, "")
}

func TestLauncherContinueWithSeatsIsRefusedNamingThePlainSeatedLaunch(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	// --continue with seats is refused by seat-resume before anything runs, naming the plain seated
	// launch; the arguments are not rewritten.
	for _, cont := range [][]string{{"--continue"}, {"-c"}, {"--", "--continue"}} {
		w.ccy(withBus, nil, append([]string{"--headless", "--prompt", "go", "--teams", "dev1@team-a"}, cont...)...)
		w.refused("--teams with '"+strings.Join(cont, " ")+"'", 64, "    ccy --teams dev1@team-a")
	}
}

func TestLauncherWithoutAgentBusOnlyATeamchatTeamGoesOn(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	w.ccy(teamsOnly, nil, "--teams", "dev1@team-a", "--headless")
	w.refused("agent-bus not installed, an agent-bus team", 78, "play-agent-bus.yml")

	w.ccy(teamsOnly, nil, "--headless", "--teams", "1@v2-team")
	w.want("agent-bus not installed, a teamchat team: the launch goes on to its next check", "1", strconv.Itoa(w.rc))

	if !w.says(headlessNeedsPrompt) {
		t.Errorf("a teamchat team without agent-bus did not reach the check after the parsing: %q", w.stderr)
	}
}

func TestLauncherAnAcceptedListGoesOnAndAPlainLaunchCallsNothing(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)

	// --headless with no --prompt is refused just after the parsing, so a launch that gets past the
	// seat check stops there: proof it went on, with nothing else run.
	w.ccy(withBus, nil, "--headless", "--teams", " dev1@team-a , qa2@team-b")
	w.want("an accepted list: the launch goes on to its next check", "1", strconv.Itoa(w.rc))

	if !w.says(headlessNeedsPrompt) {
		t.Errorf("an accepted list did not reach the check after the parsing: %q", w.stderr)
	}

	w.want("  seat check got the list as given, and take was not called yet",
		"seat check  dev1@team-a , qa2@team-b --resolved|ccy-teams internal seat-resume --relaunch= dev1@team-a,qa2@team-b --given= dev1@team-a , qa2@team-b",
		w.calls())

	// A team alone with nobody to ask still goes to the chooser, told so; it takes the seat this
	// checkout worked in, and refuses (64) only a genuine choice.
	w.ccy(withBus, nil, "--headless", "--prompt", "go", "--teams", "team-a")
	w.want("a team alone with nobody to choose: the chooser is told nobody is there, its seat checked",
		"ccy-teams choose-teams --type=podman --attended=false team-a|seat check 2@team-a --resolved",
		strings.Join(strings.SplitN(w.calls(), "|", 3)[:2], "|"))

	w.ccy(withBus, []string{"FAKE_CHOOSE_TEAMS_RC=64"}, "--headless", "--prompt", "go", "--teams", "team-a")
	w.refused("  the chooser refusing a genuine choice", 64, "")

	w.ccy(withBus, nil, "--headless")
	w.want("a plain launch in a checkout with seats: goes on as before", "1", strconv.Itoa(w.rc))
	w.want("  no agent-bus call at all", "none", w.calls())
}
