package ccylaunch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Quick Launch: the saved launch choices a launch takes (or, with nobody to ask, takes without
// asking). The launcher's load_launch_config and its Quick Launch block are cut out of the real
// launcher and run against the real Go front, which reads and writes the saved file.

type quickWorld struct {
	t                                *testing.T
	root, proj, front, failing, conf string
	out                              string
	block                            string
}

func newQuickWorld(t *testing.T) *quickWorld {
	t.Helper()

	w := &quickWorld{t: t, root: t.TempDir()}
	w.proj, w.front, w.failing = filepath.Join(w.root, "proj"), filepath.Join(w.root, "front"), filepath.Join(w.root, "front-fails")
	w.out = filepath.Join(w.root, "out")
	w.conf = filepath.Join(w.proj, ".claude", "ccy", ".last-launch.conf")

	for _, d := range []string{filepath.Join(w.proj, ".claude", "ccy"), w.front, w.failing, w.out, filepath.Join(w.root, "tell-bin")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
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

	// A front that cannot read the file, as for a permissions or read error (which root cannot be
	// given on a regular file).
	failing := "#!/bin/bash\necho \"ccy: cannot read the saved launch configuration " + w.conf + ": permission denied\" >&2\nexit 1\n"
	// A front that records how it was asked, then answers as the real one does.
	spy := "#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"" + filepath.Join(w.root, "front-asked.log") + "\"\nexec \"" + filepath.Join(w.front, "claude-yolo") + "\" \"$@\"\n"
	if err := os.MkdirAll(filepath.Join(w.root, "front-spy"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.root, "front-spy", "claude-yolo"), []byte(spy), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.failing, "claude-yolo"), []byte(failing), 0o755); err != nil {
		t.Fatal(err)
	}

	tell := "#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"" + filepath.Join(w.root, "tell.log") + "\"\n"
	if err := rootfs.WriteFile(filepath.Join(w.root, "tell-bin", "ccy-teams"), []byte(tell), 0o755); err != nil {
		t.Fatal(err)
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	fn := regexp.MustCompile(`(?ms)^load_launch_config\(\) \{$.*?^\}\n`).FindString(launcher)
	from, to := strings.Index(launcher, "# Try to load previous launch configuration"), strings.Index(launcher, "# A headless launch never unlocks an SSH key")

	if fn == "" || from < 0 || to < from {
		t.Fatal("the launcher's Quick Launch block was not found")
	}

	w.block = fn + launcher[from:to]
	w.save("personal", "/keys/id_a", "proj_net", "")

	return w
}

// saveText is a format-2 saved file's text, as the launcher writes it.
func saveText(token, keys, network, team string) string {
	return "SAVED_CONFIG_VERSION=2\nSAVED_CCY_VERSION=\"9.9.9\"\nSAVED_CCY_HASH=\"h\"\nLAST_TOKEN=\"" + token + "\"\nLAST_SSH_KEYS=\"" + keys +
		"\"\nLAST_NETWORK=\"" + network + "\"\nLAST_TEAMS=\"" + team + "\"\n"
}

// writeThroughFront pins the content as the launcher's own save does, so a launch nobody attends
// takes it (Plan 00266 K5).
func (w *quickWorld) writeThroughFront(text string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.front, "claude-yolo"), "--write-launch-config", w.proj)
	cmd.Stdin = strings.NewReader(text)

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("the front did not save the launch choices: %v\n%s", err, raw)
	}
}

func (w *quickWorld) save(token, keys, network, team string) {
	w.t.Helper()

	w.writeThroughFront(saveText(token, keys, network, team))
}

// quickRun is what the block did.
type quickRun struct {
	choices, stderr, stdout string
	rc                      int
	prompted                bool
	ran, end, kept, seats   string
	noProjectNet            bool
	netFromConfig           bool
	roles                   string
	recorded                string
}

const quickDriver = `print_error() { printf "ERROR: %s\n" "$*" >&2; }
token_expiry_label() { :; }
read() {
    if [ "$1" = -rp ]; then
        echo PROMPT >>"$OUT/prompt.log"
        [ -n "${QUICK_ANSWER+set}" ] || return 1
        printf -v "$3" "%s" "$QUICK_ANSWER"; return 0
    fi
    builtin read "$@"
}
ccy_launch_teams() { printf "%s\n" "$TEAMS_LIST" >"$OUT/teams-launched.log"; CCY_SEATS="$TEAMS_LIST"; }
ccy_nobody_to_ask() { [ "${QUICK_NOBODY:-false}" = true ]; }
ccy_launch_unattended() { [ "$HEADLESS_MODE" = true ] || ccy_nobody_to_ask || [ "$SESSION_RESTORE" = true ]; }
ccy-teams() {
    if [ "$1" = describe-seats ]; then printf "%s%s%s\n" "$3" "${4:-none}" "${4:+ (worker)}"; return 0; fi
    printf "%s\n" "$*" >>"$OUT/teams-recorded.log"; return "${FAKE_RECORD_RC:-0}"
}
CONFIG_VERSION=2 CCY_VERSION=9.9.9 CCY_HASH=h TOKEN_DIR=/nonexistent CCY_PROMPT_QUICK_LAUNCH="?"
SCRIPT_DIR="$FRONT_DIR"
HEADLESS_MODE="$HEADLESS" SESSION_RESTORE="${QUICK_RESTORE:-false}" NO_SSH_MODE="${QUICK_NO_SSH:-false}" SSH_KEYS=(${QUICK_KEYS:-}) SPECIFIED_TOKEN="${QUICK_TOKEN:-}"
SPECIFIED_NETWORK="${QUICK_NETWORK:-}" NO_NETWORK_MODE="${QUICK_NO_NETWORK:-false}" NETWORK_FROM_CONFIG=false
CREATE_TOKEN_MODE="${QUICK_CREATE_TOKEN:-}" UPDATE_TOKEN_MODE="${QUICK_UPDATE_TOKEN:-}"
TEAMS_GIVEN="${QUICK_TEAMS_GIVEN:-false}" TEAMS_LIST="${QUICK_TEAMS_LIST:-}" CCY_SEATS="" CCY_ORIG_ARGS=(--orig)
CCY_SESSION_NAME="${QUICK_SESSION-ccy-proj-1}" NO_BUS_MODE="${QUICK_NO_BUS:-false}"
. "$BLOCK" >"$OUT/stdout.txt"
printf "%s|%s" "$TEAMS_LIST" "${CCY_ORIG_ARGS[*]}" >"$OUT/teams-end.txt"
printf "%s" "${quick_kept_team:-}" >"$OUT/teams-kept.txt"
printf "%s" "$CCY_SEATS" >"$OUT/teams-seats.txt"
printf "%s" "${CCY_NO_PROJECT_NETWORK:-false}" >"$OUT/no-project-net.txt"
printf "%s" "$NETWORK_FROM_CONFIG" >"$OUT/net-from-config.txt"
printf "%s" "${quick_roles:-}" >"$OUT/roles.txt"
printf "token=%s keys=%s no_ssh=%s net=%s no_net=%s" "$SPECIFIED_TOKEN" "${SSH_KEYS[*]}" "$NO_SSH_MODE" "$SPECIFIED_NETWORK" "$NO_NETWORK_MODE"
`

// run runs the block in the project; headless is the launch's --headless, env knobs QUICK_*.
func (w *quickWorld) run(headless bool, env ...string) quickRun {
	w.t.Helper()

	for _, f := range []string{"prompt.log", "teams-launched.log", "teams-recorded.log", "stdout.txt"} {
		if err := rootfs.WriteFile(filepath.Join(w.out, f), nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	blockFile := filepath.Join(w.root, "quick.bash")
	if err := rootfs.WriteFile(blockFile, []byte(w.block), 0o600); err != nil {
		w.t.Fatal(err)
	}

	hl := "false"
	if headless {
		hl = "true"
	}

	front := w.front
	for _, e := range env {
		if e == "FRONT=spy" {
			front = filepath.Join(w.root, "front-spy")
		}

		if e == "FRONT=failing" {
			front = w.failing
		}
	}

	res := runLibIn(w.t, w.proj, append([]string{"OUT=" + w.out, "BLOCK=" + blockFile, "HEADLESS=" + hl, "FRONT_DIR=" + front, "PATH=" + filepath.Join(w.root, "tell-bin") + ":" + os.Getenv("PATH")}, env...),
		[]string{"launch-summary"}, quickDriver)

	read := func(name string) string {
		w.t.Helper()

		b, err := rootfs.ReadFile(filepath.Join(w.out, name))
		if err != nil {
			return ""
		}

		return string(b)
	}

	return quickRun{
		choices: res.stdout, stderr: res.stderr, stdout: read("stdout.txt"), rc: res.code, prompted: strings.TrimSpace(read("prompt.log")) != "",
		ran: strings.TrimSuffix(read("teams-launched.log"), "\n"), end: read("teams-end.txt"), kept: read("teams-kept.txt"), seats: read("teams-seats.txt"),
		noProjectNet: read("no-project-net.txt") == "true", netFromConfig: read("net-from-config.txt") == "true", roles: read("roles.txt"), recorded: strings.Join(strings.Split(strings.TrimSuffix(read("teams-recorded.log"), "\n"), "\n"), "|"),
	}
}

const personalChoices = "token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false"

func TestAHeadlessLaunchTakesTheSavedChoicesAndNeverAsks(t *testing.T) {
	w := newQuickWorld(t)

	res := w.run(true)
	if res.choices != personalChoices || res.rc != 0 || res.prompted {
		t.Errorf("headless with saved choices: taken, no prompt: %+v", res)
	}

	if res.stdout != "" || !strings.Contains(res.stderr, "Headless launch: using the previous configuration") {
		t.Errorf("the Quick Launch banner goes to stderr, nothing to stdout: %q %q", res.stdout, res.stderr)
	}

	if res := w.run(false); !res.prompted {
		t.Error("interactive with saved choices: the prompt is still asked")
	}

	// An interactive launch onto the default network saves no key and no network too, so a
	// headless replay of it joins the default network without detection; not --no-network.
	w.save("personal", "", "", "")

	res = w.run(true)
	if res.choices != "token=personal keys= no_ssh=true net= no_net=false" || res.prompted || !res.noProjectNet {
		t.Errorf("saved with no key and no network, those are the choices, not a menu: %+v", res)
	}

	w.save("personal", "/keys/id_a", "", "")

	if res := w.run(false); res.noProjectNet {
		t.Error("interactive, the same record: network detection as before")
	}

	if res := w.run(true, "QUICK_NO_SSH=true"); res.choices != "token= keys= no_ssh=true net= no_net=false" || res.rc != 0 || res.prompted {
		t.Errorf("a launch-choice flag: the block is not entered: %+v", res)
	}
}

func TestAHeadlessLaunchWithNothingToReplayIsRefusedWithoutAsking(t *testing.T) {
	w := newQuickWorld(t)

	w.save("", "/keys/id_a", "", "")

	if res := w.run(true); res.rc != 1 || res.prompted {
		t.Errorf("headless, saved with no token: refused, no prompt: %+v", res)
	}

	if err := os.Remove(w.conf); err != nil {
		t.Fatal(err)
	}

	res := w.run(true)
	if res.rc != 1 || res.prompted || !strings.Contains(res.stderr, "--token") {
		t.Errorf("headless with no saved choices: refused, no prompt, saying how to launch instead: %+v", res)
	}
}

func TestChoicesAContainerRewroteAreNotTakenByALaunchNobodyAttends(t *testing.T) {
	w := newQuickWorld(t)
	tell := filepath.Join(w.root, "tell.log")

	rewrite := func() {
		t.Helper()

		w.save("personal", "/keys/id_a", "proj_net", "")

		if err := rootfs.WriteFile(w.conf, []byte(saveText("personal", "/home/u/.ssh/id_other", "evil_net", "")), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := rootfs.WriteFile(tell, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rewrite()

	res := w.run(true, "CCY_PIN_LEVEL=max")
	if res.rc != 1 || res.prompted {
		t.Errorf("max, headless, choices ccy did not write: refused, no prompt: %+v", res)
	}

	if !strings.Contains(res.stderr, w.conf) || !strings.Contains(res.stderr, "ccy-teams approve last-launch "+w.proj) {
		t.Errorf("the refusal names the file and the approve verb: %q", res.stderr)
	}

	if !strings.Contains(fileText(t, tell), "internal checkout-pin tell "+w.proj+" ccy did not take") {
		t.Errorf("the refusal is told to the team's coordinator: %q", fileText(t, tell))
	}

	// An attended launch with no terminal on its stdin and stderr is refused as for one nobody attends.
	res = w.run(false, "CCY_PIN_LEVEL=max")
	if strings.Contains(res.choices, "id_other") || strings.Contains(res.choices, "evil_net") || !strings.Contains(res.stderr, "ccy-teams approve last-launch "+w.proj) ||
		!strings.Contains(res.stderr, "Reconfiguring") {
		t.Errorf("interactive with no terminal to ask at: the choices are not taken, the verb is named, each choice asked: %+v", res)
	}

	// The default level: a restore nobody attends starts with the changed choices, warns and tells.
	rewrite()

	res = w.run(false, "CCY_PIN_LEVEL=", "QUICK_RESTORE=true")
	if res.choices != "token=personal keys=/home/u/.ssh/id_other no_ssh=false net=evil_net no_net=false" || res.rc != 0 || res.prompted {
		t.Errorf("default level, a restore with changed choices: taken cleanly, no prompt: %+v", res)
	}

	if !strings.Contains(res.stderr, "pin level relaxed") || !strings.Contains(fileText(t, tell), "internal checkout-pin tell "+w.proj+" ccy applied") {
		t.Errorf("warned of on stderr and told to the coordinator: %q %q", res.stderr, fileText(t, tell))
	}
}

// A launch that already says which token, key, network or token action it wants never enters Quick
// Launch: the saved choices are not offered, not taken, and not asked about, interactive or not.
func TestALaunchThatAlreadyChoosesNeverEntersQuickLaunch(t *testing.T) {
	w := newQuickWorld(t)

	for _, c := range []struct {
		name string
		env  string
		want string
	}{
		{"--token", "QUICK_TOKEN=given", "token=given keys= no_ssh=false net= no_net=false"},
		{"--network", "QUICK_NETWORK=given_net", "token= keys= no_ssh=false net=given_net no_net=false"},
		{"--no-network", "QUICK_NO_NETWORK=true", "token= keys= no_ssh=false net= no_net=true"},
		{"--ssh-key", "QUICK_KEYS=/keys/given", "token= keys=/keys/given no_ssh=false net= no_net=false"},
		{"--no-ssh", "QUICK_NO_SSH=true", "token= keys= no_ssh=true net= no_net=false"},
		{"--create-token", "QUICK_CREATE_TOKEN=true", "token= keys= no_ssh=false net= no_net=false"},
		{"--update-token", "QUICK_UPDATE_TOKEN=true", "token= keys= no_ssh=false net= no_net=false"},
	} {
		for _, headless := range []bool{true, false} {
			res := w.run(headless, c.env)
			if res.choices != c.want || res.rc != 0 || res.prompted || strings.Contains(res.stderr, "Quick Launch") {
				t.Errorf("%s (headless %v): the saved choices are in play: %+v", c.name, headless, res)
			}
		}
	}
}

// What a taken saved network is marked as, so the launch knows the person did not name it.
func TestASavedNetworkTakenByQuickLaunchIsMarkedAsFromTheConfig(t *testing.T) {
	w := newQuickWorld(t)

	if res := w.run(true); !res.netFromConfig {
		t.Errorf("a saved network taken: not marked as from the saved choices: %+v", res)
	}

	w.save("personal", "/keys/id_a", "", "")

	if res := w.run(true); res.netFromConfig {
		t.Errorf("no saved network: nothing to mark: %+v", res)
	}

	if res := w.run(true, "QUICK_NETWORK=given_net"); res.netFromConfig {
		t.Errorf("a named network is not from the saved choices: %+v", res)
	}
}

// A saved file missing any key of the format is not taken: an empty value is a choice, a missing
// line is a file ccy did not write.
func TestASavedFileMissingAKeyOfTheFormatIsNotTaken(t *testing.T) {
	w := newQuickWorld(t)

	full := saveText("personal", "/keys/id_a", "proj_net", "")

	for _, key := range []string{"LAST_TOKEN", "LAST_SSH_KEYS", "LAST_NETWORK", "LAST_TEAMS"} {
		var kept []string

		for _, line := range strings.Split(strings.TrimSuffix(full, "\n"), "\n") {
			if !strings.HasPrefix(line, key+"=") {
				kept = append(kept, line)
			}
		}

		if err := rootfs.WriteFile(w.conf, []byte(strings.Join(kept, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		res := w.run(false, "CCY_PIN_LEVEL=")
		if res.prompted || strings.Contains(res.choices, "personal") || !strings.Contains(res.stderr, "has no "+key+" line") {
			t.Errorf("a saved file with no %s line: %+v", key, res)
		}
	}
}

// The front is told whether anybody can be asked about changed choices: a headless launch, a
// restore and a launch with no terminal say unattended, an ordinary one attended.
func TestTheFrontIsToldWhetherTheLaunchIsAttended(t *testing.T) {
	w := newQuickWorld(t)
	asked := filepath.Join(w.root, "front-asked.log")

	for _, c := range []struct {
		name     string
		headless bool
		env      []string
		want     string
	}{
		{"an ordinary launch", false, nil, "attended"},
		{"a headless launch", true, nil, "unattended"},
		{"a restore", false, []string{"QUICK_RESTORE=true"}, "unattended"},
		{"a launch with no terminal", false, []string{"QUICK_NOBODY=true"}, "unattended"},
	} {
		if err := rootfs.WriteFile(asked, nil, 0o600); err != nil {
			t.Fatal(err)
		}

		w.run(c.headless, append([]string{"FRONT=spy"}, c.env...)...)

		if got := strings.TrimSpace(fileText(t, asked)); got != "--read-launch-config "+w.proj+" "+c.want {
			t.Errorf("%s: the front was asked %q, want --read-launch-config %s %s", c.name, got, w.proj, c.want)
		}
	}
}

// The roles saved with the team come back with the team, for the summary to show and change.
func TestTheSavedRolesAreReadBackWithTheSavedTeam(t *testing.T) {
	w := newQuickWorld(t)

	w.writeThroughFront(saveText("personal", "/keys/id_a", "proj_net", "1@dev-team") + "LAST_TEAM_ROLES=\"dev-team=worker\"\n")

	if res := w.run(false, "QUICK_ANSWER=y"); res.roles != "dev-team=worker" {
		t.Errorf("the saved roles are not read back: %q (%+v)", res.roles, res)
	}

	w.writeThroughFront(saveText("personal", "/keys/id_a", "proj_net", "1@dev-team"))

	if res := w.run(false, "QUICK_ANSWER=y"); res.roles != "" {
		t.Errorf("no saved roles: none shown: %q", res.roles)
	}
}
