package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// The real launcher, installed as play-claude-yolo.yml lays it out (the Go front built here as
// claude-yolo, the launcher beside it as claude-yolo.bash, its lib/ beside both), run in a
// throwaway repository against fake agent-bus and ccy-teams programs. The engine and the SSH tools
// record every call and refuse it: none may be reached by a launch that must be refused first.

type launchWorld struct {
	*seatWorld
	repo, home, stubBin, front, launcher, toolsLog string
}

type launchRun struct {
	rc  int
	err string
}

func newLaunchWorld(t *testing.T) *launchWorld {
	t.Helper()

	w := &launchWorld{seatWorld: newSeatWorld(t)}
	w.repo, w.home = filepath.Join(w.root, "repo"), filepath.Join(w.root, "home")
	w.stubBin, w.front = filepath.Join(w.root, "stub-bin"), filepath.Join(w.root, "front")
	w.toolsLog = filepath.Join(w.root, "tools.log")

	for _, d := range []string{
		filepath.Join(w.repo, ".claude", "ccy", "pingbus", "seats", "team-a", "dev1"), w.stubBin, w.front, filepath.Join(w.root, "run"),
		filepath.Join(w.home, ".config", "systemd", "user"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	// The container limits ccy settles before it starts any container: the agents slice's unit.
	if err := rootfs.WriteFile(filepath.Join(w.home, ".config", "systemd", "user", "agents.slice"), []byte("[Slice]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if raw, err := exec.CommandContext(t.Context(), "git", "-C", w.repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, raw)
	}

	for _, tool := range []string{"podman", "ssh", "ssh-add"} {
		script := "#!/usr/bin/env bash\nprintf '" + tool + " %s\\n' \"$*\" >>\"" + w.toolsLog + "\"\nexit 1\n"
		if err := rootfs.WriteFile(filepath.Join(w.stubBin, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	if err := os.CopyFS(filepath.Join(w.front, "lib"), os.DirFS(filepath.Join(launcherDir(t), "lib"))); err != nil {
		t.Fatal(err)
	}

	w.launcher = filepath.Join(w.front, "claude-yolo.bash")

	if err := rootfs.WriteFile(w.launcher, []byte(fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))), 0o755); err != nil {
		t.Fatal(err)
	}

	w.write("tools.log", "")

	return w
}

// ccy runs the installed launcher in the repository: "with-bus" puts the fake agent-bus on PATH,
// "teams-only" a host with ccy-teams and no agent-bus, "no-bus" neither.
func (w *launchWorld) ccy(mode string, env []string, args ...string) launchRun {
	w.t.Helper()

	path := w.stubBin + ":/usr/bin:/bin"

	switch mode {
	case "with-bus":
		path = w.bin + ":" + path
	case "teams-only":
		path = w.teamsOnlyBin + ":" + path
	}

	w.write("bus.log", "")
	w.write("tools.log", "")

	ctx, cancel := context.WithTimeout(w.t.Context(), allowedRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{w.launcher}, args...)...)
	cmd.Dir = w.repo
	cmd.Env = append(inherited(), append([]string{
		"HOME=" + w.home, "PATH=" + path, "CCY_CONTAINER_ENGINE=podman", "TERM=dumb", "XDG_RUNTIME_DIR=" + filepath.Join(w.root, "run"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "XDG_CONFIG_HOME=" + filepath.Join(w.home, ".config"), "CCY_MEMORY_MAX=4g",
		"FAKE_BUS_LOG=" + w.log, "FAKE_REAL_DATE=/usr/bin/date",
	}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := launchRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("the launcher did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the launcher did not end in time (it asked itself something?):\n%s", errOut.String())
		}

		res.rc = exit.ExitCode()
	}

	res.err = errOut.String()

	return res
}

// noSessionTools: no container started and no SSH reached.
func (w *launchWorld) noSessionTools() bool {
	w.t.Helper()

	for _, l := range strings.Split(w.text("tools.log"), "\n") {
		if strings.HasPrefix(l, "podman run") || strings.HasPrefix(l, "ssh") {
			return false
		}
	}

	return true
}

func (w *launchWorld) nothingRan() bool { return w.calls() == "none" && w.noSessionTools() }

func TestTheInstalledLaunchersSiblingFrontIsTheFrontNotItself(t *testing.T) {
	w := newLaunchWorld(t)

	front, err := os.Stat(filepath.Join(w.front, "claude-yolo"))
	if err != nil {
		t.Fatal(err)
	}

	launcher, err := os.Stat(w.launcher)
	if err != nil {
		t.Fatal(err)
	}

	if os.SameFile(front, launcher) {
		t.Error("the installed launcher's sibling claude-yolo is the launcher itself")
	}
}

func TestABareTeamsFlagWithNobodyToChooseIsRefusedBeforeAnythingRuns(t *testing.T) {
	w := newLaunchWorld(t)

	for _, bare := range [][]string{{"--headless", "--teams"}, {"--teams", "--headless"}, {"--teams=", "--headless"}, {"--headless", "--teams", "--prompt", "go"}} {
		res := w.ccy("with-bus", nil, bare...)
		if res.rc != 64 || !strings.Contains(res.err, "needs a terminal: run it at a terminal, or name the team, --teams <team>") || w.calls() != "seat check  --resolved" {
			t.Errorf("bare %v, nobody to choose: rc=%d calls=%q\n%s", bare, res.rc, w.calls(), res.err)
		}
	}

	w.ccy("with-bus", []string{"FAKE_CHOOSE_TEAMS_RC=1"}, "--teams", "dev1@team-a", "--headless")

	if strings.Contains(w.text("bus.log"), "choose-teams") {
		t.Errorf("an explicit --teams never asks ccy-teams: %q", w.calls())
	}

	res := w.ccy("with-bus", nil, "--teams", "dev1@team-a", "--teams", "qa2@team-b", "--headless")
	if res.rc != 64 || !strings.Contains(res.err, "once") || !w.nothingRan() {
		t.Errorf("--teams given twice: rc=%d nothing ran %v\n%s", res.rc, w.nothingRan(), res.err)
	}

	if res := w.ccy("with-bus", nil, "--teams=dev1@team-a", "--teams", "qa2@team-b", "--headless"); res.rc != 64 {
		t.Errorf("--teams= then --teams: rc=%d, want 64", res.rc)
	}
}

func TestTheSeatChecksCodeIsTheLaunchsExitCode(t *testing.T) {
	w := newLaunchWorld(t)

	res := w.ccy("with-bus", []string{"FAKE_CHECK_RC=64"}, "--teams", "dev1@t,dev2@t", "--headless")
	if res.rc != 64 || w.calls() != "seat check dev1@t,dev2@t --resolved" || !w.noSessionTools() {
		t.Errorf("seat check's 64 is the launch's exit code, agent-bus asked once, no SSH or engine work: rc=%d calls=%q", res.rc, w.calls())
	}

	res = w.ccy("with-bus", []string{"FAKE_CHECK_RC=78"}, "--teams", "dev1@elsewhere", "--headless")
	if res.rc != 78 || !w.noSessionTools() {
		t.Errorf("seat check's 78 (a team not running here) is the launch's exit code: rc=%d", res.rc)
	}
}

func TestAContinueWithSeatsIsRefusedBeforeAnythingRuns(t *testing.T) {
	w := newLaunchWorld(t)

	for _, cont := range [][]string{{"--continue"}, {"-c"}, {"--", "--continue"}} {
		res := w.ccy("with-bus", nil, append([]string{"--headless", "--prompt", "go", "--teams", "dev1@team-a"}, cont...)...)
		if res.rc != 64 || !strings.Contains(res.err, "    ccy --teams dev1@team-a") || !w.noSessionTools() {
			t.Errorf("--teams with %v: rc=%d, want 64 naming the plain seated launch, no SSH, engine or token work\n%s", cont, res.rc, res.err)
		}
	}

	// What the shell hands ccy for an unquoted `--teams dev1@dev-team, qa2@other-team`.
	res := w.ccy("with-bus", nil, "--headless", "--prompt", "go", "--teams", "dev1@dev-team,", "qa2@other-team")
	if res.rc != 64 || !strings.Contains(res.err, "empty item") || !w.noSessionTools() {
		t.Errorf("the unquoted-space form: rc=%d, want 64 naming the trailing comma\n%s", res.rc, res.err)
	}

	if !strings.Contains(res.err, "The shell split the list at a space") || !strings.Contains(res.err, "--teams 'dev1@dev-team, qa2@other-team'") {
		t.Errorf("the unquoted-space form must say where the shell split the list and how to write it:\n%s", res.err)
	}

	res = w.ccy("with-bus", nil, "--headless", "--prompt", "go", "--no-bus", "--teams", "dev1@team-a")
	if res.rc != 64 || !strings.Contains(res.err, "--no-bus leaves the agent team bus out") || !w.nothingRan() {
		t.Errorf("--no-bus beside a team: rc=%d, want 64 before anything runs\n%s", res.rc, res.err)
	}
}

func TestWithoutAgentBusOnlyAnAgentBusTeamIsRefused(t *testing.T) {
	w := newLaunchWorld(t)

	res := w.ccy("teams-only", nil, "--teams", "dev1@team-a", "--headless")
	if res.rc != 78 || !strings.Contains(res.err, "play-agent-bus.yml") {
		t.Errorf("agent-bus not installed, an agent-bus team: rc=%d, want 78 naming the play\n%s", res.rc, res.err)
	}

	res = w.ccy("teams-only", nil, "--headless", "--teams", "1@v2-team")
	if res.rc != 1 || !strings.Contains(res.err, "--headless flag requires --prompt") {
		t.Errorf("agent-bus not installed, a teamchat team: the launch goes on to its next check: rc=%d\n%s", res.rc, res.err)
	}
}

func TestAnAcceptedListLetsTheLaunchGoOnAndNothingElseRuns(t *testing.T) {
	w := newLaunchWorld(t)

	// --headless with no --prompt is refused just after the parsing, so a launch that gets past
	// the seat check stops there: proof it went on.
	res := w.ccy("with-bus", nil, "--headless", "--teams", " dev1@team-a , qa2@team-b")
	if res.rc != 1 || !strings.Contains(res.err, "--headless flag requires --prompt") {
		t.Errorf("an accepted list: the launch goes on to its next check: rc=%d\n%s", res.rc, res.err)
	}

	got := w.calls()
	if i := strings.LastIndex(got, " --before="); i >= 0 {
		got = got[:i]
	}

	same(t, "the seat check got the list as given, and take was not called yet",
		"seat check  dev1@team-a , qa2@team-b --resolved|ccy-teams internal seat-resume --relaunch= dev1@team-a,qa2@team-b --given= dev1@team-a , qa2@team-b", got)

	// A team alone with nobody to ask still goes to the chooser, told so; it takes the seat this
	// checkout worked in, and refuses only a genuine choice.
	w.ccy("with-bus", nil, "--headless", "--prompt", "go", "--teams", "team-a")
	same(t, "a team alone, headless: the chooser is told nobody is there, its seat checked",
		"ccy-teams choose-teams --type=podman --attended=false team-a|seat check 2@team-a --resolved", strings.Join(strings.SplitN(w.calls(), "|", 3)[:2], "|"))

	if !strings.Contains(w.calls(), "internal seat-resume --relaunch= 2@team-a --given=team-a --before=") {
		t.Errorf("seats the chooser picked are resumed with the list as the person gave it: %q", w.calls())
	}

	res = w.ccy("with-bus", []string{"FAKE_CHOOSE_TEAMS="}, "--headless", "--prompt", "go", "--teams", "team-a")
	if res.rc != 0 || strings.Contains(w.calls(), "seat check") || !w.noSessionTools() {
		t.Errorf("leaving the chooser (it printed no list) ends the launch quietly: rc=%d calls=%q", res.rc, w.calls())
	}

	res = w.ccy("with-bus", []string{"FAKE_CHOOSE_TEAMS_RC=64"}, "--headless", "--prompt", "go", "--teams", "team-a")
	if res.rc != 64 || !w.noSessionTools() {
		t.Errorf("the chooser refusing a genuine choice is the launch's 64: rc=%d", res.rc)
	}
}

func TestAPlainLaunchCallsNoAgentBus(t *testing.T) {
	w := newLaunchWorld(t)

	res := w.ccy("with-bus", nil, "--headless")
	if res.rc != 1 || w.calls() != "none" {
		t.Errorf("a plain launch in a checkout with seats goes on as before, with no agent-bus call: rc=%d calls=%q", res.rc, w.calls())
	}

	if res := w.ccy("no-bus", nil, "--headless"); !strings.Contains(res.err, "--headless flag requires --prompt") {
		t.Errorf("a plain launch needs no agent-bus installed:\n%s", res.err)
	}
}
