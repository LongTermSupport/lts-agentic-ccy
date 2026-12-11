package ccylaunch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/matrixclients"
)

// cc's agent team bus library puts the desktop session in teams as host members. Each property a
// later edit could quietly lose is checked here against the real library: the argument split, the
// chooser called with the host type and the list it prints checked by the seat check, the seats
// taken as host, the launch block, cc's deny rules and the command line. A fake ccy-teams and a
// fake agent-bus stand in for the two programs and log every call.

// fakeAgentBusSeats: `seat check` prints its list back, `seat take` records its argv and makes
// each seat's directory, as the real one does.
const fakeAgentBusSeats = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/agent-bus.calls"
case "$1 $2" in
    "seat check") [ -z "${FAKE_CHECK_RC:-}" ] || exit "$FAKE_CHECK_RC"; [ -n "$3" ] || exit 64; printf '%s\n' "$3" ;;
    "seat take")
        [ -z "${FAKE_TAKE_RC:-}" ] || exit "$FAKE_TAKE_RC"
        IFS=, read -ra refs <<<"$3"
        for ref in "${refs[@]}"; do
            mkdir -p ".claude/ccy/pingbus/seats/${ref#*@}/${ref%@*}"
            printf 'CHANGED\tseat %s\n' "$ref"
        done
        ;;
    *) exit 64 ;;
esac
`

// fakeCcyTeams: choose-teams prints the chosen file (exit FAKE_CHOOSE_RC); describe-seats prints a
// block for the list; internal seat-check and seat-take are agent-bus's, as the real verbs are.
const fakeCcyTeams = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/ccy-teams.calls"
case "$1 $2" in
    "choose-teams "*) cat "$FAKE_WORK/chosen"; exit "${FAKE_CHOOSE_RC:-0}" ;;
    "describe-seats --block") [ -z "${FAKE_BLOCK_RC:-}" ] || exit "$FAKE_BLOCK_RC"; printf 'This session is on teams: %s\n' "$3" ;;
    "internal seat-check" | "internal seat-take") verb=${2#seat-}; shift 2; exec agent-bus seat "$verb" "$@" ;;
    *) exit 64 ;;
esac
`

type ccWorld struct {
	t         *testing.T
	root, bin string
	lib, deny string
}

type ccRun struct {
	stdout, stderr string
	code           int
}

func newCcWorld(t *testing.T) *ccWorld {
	t.Helper()

	for _, tool := range []string{"git", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed: %v", tool, err)
		}
	}

	dir := filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code")
	w := &ccWorld{t: t, root: t.TempDir(), lib: filepath.Join(dir, "cc-teams.bash"), deny: filepath.Join(dir, "cc-teams-settings.json")}
	w.bin = filepath.Join(w.root, "bin")

	fileText(t, w.lib)
	fileText(t, filepath.Join(launcherDir(t), "lib", "common-pure.bash"))

	if err := os.MkdirAll(w.bin, 0o750); err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{"agent-bus": fakeAgentBusSeats, "ccy-teams": fakeCcyTeams} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w.set("chosen", "")
	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")

	return w
}

func (w *ccWorld) set(name, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *ccWorld) text(name string) string {
	w.t.Helper()

	return fileText(w.t, filepath.Join(w.root, name))
}

func (w *ccWorld) lines(name string) []string {
	w.t.Helper()

	text := strings.TrimSuffix(w.text(name), "\n")
	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// run sources the libraries as cc does, replaces tmux's session name with FAKE_SESSION
// ("" is outside ccy's tmux), and runs the body in dir.
func (w *ccWorld) run(dir string, env []string, body string) ccRun {
	w.t.Helper()

	script := "set -uo pipefail\nsource \"" + filepath.Join(launcherDir(w.t), "lib", "common-pure.bash") + "\"\nsource \"" + w.lib +
		"\"\nCC_TEAMS_CCY_TEAMS=\"" + filepath.Join(w.bin, "ccy-teams") + "\"\n" +
		"ccy_tmux_current_session() { printf '%s\\n' \"${FAKE_SESSION-cc-proj}\"; }\n" + body
	file := filepath.Join(w.root, "driver.bash")

	if err := rootfs.WriteFile(file, []byte(script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", file)
	cmd.Dir = dir
	cmd.Env = append(inherited(), append([]string{"PATH=" + w.bin + ":" + os.Getenv("PATH"), "FAKE_WORK=" + w.root}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := ccRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

const splitReport = `rc=$?; printf '%s|%s|%s|%s' "$rc" "$CC_TEAMS_GIVEN|$CC_TEAMS_BUS" "$CC_TEAMS_LIST" "${CC_TEAMS_REST[*]}"`

func TestCcSplitsItsTeamsArgumentsAndKeepsTheRest(t *testing.T) {
	w := newCcWorld(t)

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"--teams <team> is taken out":                            {[]string{"--teams", "long-term-support", "--resume", "abc"}, "0|true|false|long-term-support|--resume abc"},
		"--teams=<list> takes several teams":                     {[]string{"--model", "x", "--teams=1@dev-team,qa2@other"}, "0|true|false|1@dev-team,qa2@other|--model x"},
		"no --teams: nothing given, every argument kept":         {[]string{"--resume"}, "0|false|false||--resume"},
		"bare --teams at the end is a chooser launch":            {[]string{"--teams"}, "0|true|false||"},
		"an option where the list belongs means it was left out": {[]string{"--teams", "--resume", "abc"}, "0|true|false||--resume abc"},
		"--teams= is a chooser launch too":                       {[]string{"--teams=", "--model", "x"}, "0|true|false||--model x"},
		"--teams twice is refused 64":                            {[]string{"--teams", "a", "--teams", "b"}, "64|true|false|a|"},
		"--bus is the bus on no team":                            {[]string{"--bus", "--resume", "abc"}, "0|true|true||--resume abc"},
		"--teams alone is not --bus":                             {[]string{"--teams", "1@a"}, "0|true|false|1@a|"},
		"--bus then --teams is refused 64":                       {[]string{"--bus", "--teams", "1@a"}, "64|true|true||"},
	} {
		w.set("chosen", "")

		res := w.runArgs(tc.args)
		if res != tc.want {
			t.Errorf("%s: got %q, want %q", name, res, tc.want)
		}
	}
}

// runArgs runs cc_teams_split_args with these arguments and returns its report.
func (w *ccWorld) runArgs(args []string, env ...string) string {
	w.t.Helper()

	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = strconv.Quote(a)
	}

	return w.run(w.root, env, "cc_teams_split_args "+strings.Join(quoted, " ")+"\n"+splitReport+"\n").stdout
}

func TestPlainCcJoinsTheOneTeamItsCheckoutHoldsAHostSeatOf(t *testing.T) {
	w := newCcWorld(t)

	w.set("chosen", "lts-v2\n")

	if got := w.runArgs([]string{"--resume", "abc"}); got != "0|true|false|lts-v2|--resume abc" {
		t.Errorf("plain cc joins the team its seat is in, as cc --teams <team>: %q", got)
	}

	if calls := w.lines("ccy-teams.calls"); !slices.Equal(calls, []string{"choose-teams --type=host --seated"}) {
		t.Errorf("plain cc asks the chooser which team this checkout holds a host seat of: %q", calls)
	}

	w.set("chosen", "")

	if got := w.runArgs([]string{"--resume", "abc"}); got != "0|false|false||--resume abc" {
		t.Errorf("with no seat here plain cc joins nothing: %q", got)
	}

	w.set("chosen", "lts-v2\n")
	w.set("ccy-teams.calls", "")

	if got := w.runArgs([]string{"--no-teams", "--resume", "abc"}); got != "0|false|false||--resume abc" || len(w.lines("ccy-teams.calls")) != 0 {
		t.Errorf("--no-teams asks nothing, joins nothing and claude never sees the flag: %q, calls %q", got, w.lines("ccy-teams.calls"))
	}

	if got := w.runArgs([]string{"--resume", "abc"}, "FAKE_SESSION="); !strings.HasPrefix(got, "0|false|") || len(w.lines("ccy-teams.calls")) != 0 {
		t.Errorf("outside ccy's tmux plain cc asks nothing (a teamchat seat needs its session name): %q", got)
	}

	if got := w.runArgs([]string{"--resume", "abc"}, "FAKE_CHOOSE_RC=1"); !strings.HasPrefix(got, "1|") {
		t.Errorf("a chooser that fails is cc's exit: %q", got)
	}
}

// chooseReport prints the exit status, stdout is checked separately.
const chooseReport = `cc_teams_choose; rc=$?; printf 'rc=%s seats=%s' "$rc" "${CC_TEAMS_SEATS-}" >&2`

func TestTheChooserIsAskedAsHostAndItsListIsSeatChecked(t *testing.T) {
	w := newCcWorld(t)

	w.set("chosen", "1@dev-team,2@other\n")

	res := w.run(w.root, nil, "CC_TEAMS_GIVEN=true CC_TEAMS_BUS=false CC_TEAMS_LIST=dev-team CC_TEAMS_SEATS=\n"+chooseReport+"\n")
	if !strings.Contains(res.stderr, "rc=0 seats=1@dev-team,2@other") || res.stdout != "" {
		t.Errorf("attended: the chooser's list is the seats and nothing is on stdout: %q %q", res.stderr, res.stdout)
	}

	if got := w.lines("ccy-teams.calls"); !slices.Equal(got, []string{"choose-teams --type=host dev-team", "internal seat-check 1@dev-team,2@other"}) {
		t.Errorf("the chooser is asked as host with the list as given, then the seat check: %q", got)
	}

	if got := w.lines("agent-bus.calls"); !slices.Equal(got, []string{"seat check 1@dev-team,2@other"}) {
		t.Errorf("agent-bus checks what the chooser printed: %q", got)
	}

	w.set("ccy-teams.calls", "")
	w.run(w.root, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\n"+chooseReport+"\n")

	if got := w.lines("ccy-teams.calls"); len(got) == 0 || got[0] != "choose-teams --type=host " {
		t.Errorf("bare --teams passes an empty list: %q", got)
	}

	w.set("chosen", "")

	if res := w.run(w.root, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\n(cc_teams_choose); echo \"rc=$?\"\n"); res.stdout != "rc=0\n" {
		t.Errorf("leaving the chooser (it printed nothing) ends cc quietly with 0: %q", res.stdout)
	}

	w.set("chosen", "1@x\n")

	if res := w.run(w.root, []string{"FAKE_CHOOSE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\n(cc_teams_choose); echo \"rc=$?\"\n"); !strings.Contains(res.stdout, "rc=1") {
		t.Errorf("a declined consent or a failed chooser is cc's exit: %q", res.stdout)
	}

	w.set("chosen", "1@dev-team\n")
	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")
	w.run(w.root, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST=1@dev-team\ncc_teams_choose </dev/null\n")

	if got := w.lines("ccy-teams.calls"); len(got) == 0 || got[0] != "choose-teams --type=host 1@dev-team" {
		t.Errorf("the chooser is always asked, a full list and no terminal included (Go decides): %q", got)
	}

	w.set("agent-bus.calls", "")

	if res := w.run(w.root, []string{"FAKE_CHOOSE_RC=78"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=1@dev-team\n(cc_teams_choose); echo \"rc=$?\"\n"); !strings.Contains(res.stdout, "rc=78") || len(w.lines("agent-bus.calls")) != 0 {
		t.Errorf("the chooser refusing for want of a terminal (78) is cc's exit, agent-bus never called: %q", res.stdout)
	}

	if res := w.run(w.root, []string{"FAKE_CHECK_RC=64"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=dev-team\ncc_teams_choose; echo \"rc=$?\"\n"); !strings.Contains(res.stdout, "rc=64") {
		t.Errorf("agent-bus refusing the list is cc's exit: %q", res.stdout)
	}
}

func TestBusAsksOnlyTheConsentAndMakesNoSeat(t *testing.T) {
	w := newCcWorld(t)

	res := w.run(w.root, nil, "CC_TEAMS_BUS=true CC_TEAMS_LIST= CC_TEAMS_SEATS=\n"+chooseReport+"\n")
	if !strings.Contains(res.stderr, "rc=0 seats=") {
		t.Errorf("--bus: %q", res.stderr)
	}

	if got := w.lines("ccy-teams.calls"); !slices.Equal(got, []string{"choose-teams --type=host --bus "}) || len(w.lines("agent-bus.calls")) != 0 {
		t.Errorf("--bus asks the chooser only the consent, with the list (none), and checks no seat: %q", got)
	}

	if res := w.run(w.root, []string{"FAKE_CHOOSE_RC=1"}, "CC_TEAMS_BUS=true CC_TEAMS_LIST=\n(cc_teams_choose); echo \"rc=$?\"\n"); !strings.Contains(res.stdout, "rc=1") {
		t.Errorf("--bus with a declined consent is cc's exit: %q", res.stdout)
	}
}

func TestTheSeatsAreTakenAsHostAndTheBlockIsShownOnStderr(t *testing.T) {
	w := newCcWorld(t)
	checkout := filepath.Join(w.root, "checkout")

	if err := os.MkdirAll(checkout, 0o750); err != nil {
		t.Fatal(err)
	}

	res := w.run(checkout, nil, "CC_TEAMS_SEATS=2@dev-team,1@other\ncc_teams_take\n")
	if res.code != 0 || res.stdout != "" {
		t.Errorf("take: exit %d, stdout %q", res.code, res.stdout)
	}

	if got := w.lines("agent-bus.calls"); !slices.Equal(got, []string{"seat take 2@dev-team,1@other --type=host"}) {
		t.Errorf("take names every seat and the host type: %q", got)
	}

	for _, seat := range []string{"dev-team/2", "other/1"} {
		if _, err := os.Stat(filepath.Join(checkout, ".claude", "ccy", "pingbus", "seats", seat)); err != nil {
			t.Errorf("the seat %s does not exist: %v", seat, err)
		}
	}

	if !slices.Contains(w.lines("ccy-teams.calls"), "describe-seats --block 2@dev-team,1@other") {
		t.Errorf("the launch block is asked for the seats: %q", w.lines("ccy-teams.calls"))
	}

	if !strings.Contains(res.stderr, "This session is on teams: 2@dev-team,1@other") {
		t.Errorf("the block is on stderr: %q", res.stderr)
	}

	if strings.Contains(w.text("ccy-teams.calls"), "--sentence") {
		t.Error("no sentence naming the handles is made: the teams may change")
	}
}

// repoDir makes an empty git repository named name under the world's root.
func (w *ccWorld) repoDir(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	if raw, err := exec.CommandContext(w.t.Context(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		w.t.Fatalf("git init: %v\n%s", err, raw)
	}

	return dir
}

func (w *ccWorld) privateDir() string {
	w.t.Helper()

	dir := filepath.Join(w.root, "tmp")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	return dir
}

func TestPrepareRunsChooserTakeAndCommandInOrder(t *testing.T) {
	w := newCcWorld(t)
	repo, tmp := w.repoDir("repo"), w.privateDir()

	w.set("chosen", "1@dev-team\n")

	res := w.run(repo, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\necho $$ >\"$FAKE_WORK/pid\"\ncc_teams_prepare \""+tmp+"\" --resume x\nrc=$?\nprintf '%s\\n' \"$rc\" \"${CC_TEAMS_CMD[@]}\" >\"$FAKE_WORK/cmd\"\n")
	if res.code != 0 {
		t.Fatalf("prepare: exit %d\n%s", res.code, res.stderr)
	}

	if got := w.lines("ccy-teams.calls"); !slices.Equal(got, []string{
		"choose-teams --type=host ", "internal seat-check 1@dev-team", "internal seat-take 1@dev-team --type=host", "describe-seats --block 1@dev-team",
	}) {
		t.Errorf("chooser first, then the seat check, then take, then the block: %q", got)
	}

	if got := w.lines("agent-bus.calls"); !slices.Equal(got, []string{"seat check 1@dev-team", "seat take 1@dev-team --type=host"}) {
		t.Errorf("agent-bus saw check then take: %q", got)
	}

	if _, err := os.Stat(filepath.Join(repo, ".claude", "ccy", "pingbus", "seats", "dev-team", "1")); err != nil {
		t.Errorf("the seat does not exist: %v", err)
	}

	// $$ in the driver is the driver's own pid, which cc-run is told so it can follow cc.
	cmd := w.lines("cmd")
	if len(cmd) < 12 || cmd[0] != "0" || !slices.Equal(cmd[1:5], []string{filepath.Join(w.bin, "ccy-teams"), "internal", "cc-run", tmp}) ||
		!slices.Equal(cmd[5:7], []string{repoRoot(t, repo), "cc-proj"}) || !slices.Equal(cmd[8:], []string{"1@dev-team", "false", "--", "--resume", "x"}) {
		t.Errorf("the command is cc-run with the session, cc's pid, the seats and the claude arguments: %q", cmd)
	}

	if pid := strings.TrimSpace(w.text("pid")); cmd[7] != pid {
		t.Errorf("cc-run is told cc's own pid %q, got %q", pid, cmd[7])
	}

	w.set("agent-bus.calls", "")

	declined := w.run(repo, []string{"FAKE_CHOOSE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS=\ncc_teams_prepare \""+tmp+"\"\n")
	if declined.code != 1 || strings.Contains(w.text("agent-bus.calls"), "seat take") {
		t.Errorf("a declined consent stops prepare (1) before any seat is taken: exit %d", declined.code)
	}
}

func TestPrepareStopsBeforeAnythingIsMadeWhenTheStartIsRefused(t *testing.T) {
	w := newCcWorld(t)
	repo, tmp := w.repoDir("repo"), w.privateDir()

	w.set("chosen", "1@dev-team\n")

	failed := w.run(repo, []string{"FAKE_TAKE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS= CC_TEAMS_CMD=()\ncc_teams_prepare \""+tmp+"\"\necho \"rc=$? cmd=${#CC_TEAMS_CMD[@]}\"\n")
	if !strings.Contains(failed.stdout, "rc=1 cmd=0") {
		t.Errorf("seats that cannot be taken stop prepare before any command is built: %q %q", failed.stdout, failed.stderr)
	}

	w.set("chosen", "")

	quiet := w.run(repo, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS= CC_TEAMS_CMD=()\ncc_teams_prepare \""+tmp+"\"\necho after\n")
	if quiet.code != 0 || strings.Contains(quiet.stdout, "after") {
		t.Errorf("leaving the chooser ends cc quietly, not on to the command: exit %d %q", quiet.code, quiet.stdout)
	}

	w.set("chosen", "1@dev-team\n")

	untouched := w.repoDir("untouched")

	if r := w.run(untouched, []string{"FAKE_CHOOSE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\ncc_teams_prepare \""+tmp+"\"\n"); r.code != 1 {
		t.Errorf("a declined consent: exit %d, want 1", r.code)
	}

	if _, err := os.Stat(filepath.Join(untouched, ".claude", "ccy")); err == nil {
		t.Error("a declined consent made .claude/ccy/ in the checkout")
	}

	bus := w.repoDir("bus")
	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")

	if r := w.run(bus, nil, "CC_TEAMS_BUS=true CC_TEAMS_LIST= CC_TEAMS_SEATS=\ncc_teams_prepare \""+tmp+"\"\nprintf '%s\\n' \"${CC_TEAMS_CMD[@]}\" >\"$FAKE_WORK/buscmd\"\n"); r.code != 0 {
		t.Errorf("--bus prepare: exit %d\n%s", r.code, r.stderr)
	}

	if cmd := w.lines("buscmd"); len(cmd) < 10 || !slices.Equal(cmd[7:], []string{"", "true", "--"}) {
		t.Errorf("--bus: cc-run gets no seats and the bus flag: %q", cmd)
	}

	if got := w.lines("ccy-teams.calls"); !slices.Equal(got, []string{"choose-teams --type=host --bus "}) || len(w.lines("agent-bus.calls")) != 0 {
		t.Errorf("--bus: the consent, no seat (cc-run writes the membership on no team): %q", got)
	}
}

func repoRoot(t *testing.T, dir string) string {
	t.Helper()

	raw, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(raw))
}

func TestCcsDenyRulesKeepTheSignInAndTheKeyringOutOfReach(t *testing.T) {
	w := newCcWorld(t)

	var settings struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}

	if err := json.Unmarshal([]byte(fileText(t, w.deny)), &settings); err != nil {
		t.Fatal(err)
	}

	// Rules match command text and are case sensitive, so the Secret Service's lower-case bus
	// name and its capitalised interface are both denied.
	// Every client of the one Matrix client list: its Flatpak data, and each native folder with its
	// named profiles, denied to Read and Edit, and the same paths and app ids to Bash.
	clients, err := matrixclients.Load()
	if err != nil {
		t.Fatal(err)
	}

	if names := clients.Names(matrixclients.AppIDs(clients.Clients)); names != "Element, Nheko and Lightning" {
		t.Fatalf("the Matrix client list names %q, want Element, Nheko and Lightning", names)
	}

	dot := "."
	want := []string{
		"Read(~/.local/share/keyrings/**)", "Edit(~/.local/share/keyrings/**)",
		"Edit(~/.config/pingbus/**)",
		"Bash(*secret-tool*)", "Bash(*keyring*)", "Bash(*freedesktop" + dot + "Secret*)", "Bash(*freedesktop" + dot + "secrets*)",
		"Bash(*IndexedDB*)", "Bash(*Local Storage*)",
	}

	for _, client := range clients.Clients {
		paths := []string{client.FlatpakDir() + "/**"}
		want = append(want, "Bash(*"+client.AppID+"*)")

		for _, native := range client.Native {
			paths = append(paths, native.Parent+"/"+native.Name+"/**")
			want = append(want, "Bash(*"+native.Parent+"/"+native.Name+"*)")

			if native.Profiles {
				paths = append(paths, native.Parent+"/"+native.Name+"-*/**")
			}
		}

		for _, path := range paths {
			want = append(want, "Read(~/"+path+")", "Edit(~/"+path+")")
		}
	}

	for _, rule := range want {
		if !slices.Contains(settings.Permissions.Deny, rule) {
			t.Errorf("cc's settings no longer deny %s", rule)
		}
	}
}

func TestTheLibraryHoldsNoFileSystemStepOrDeadBranchOfItsOwn(t *testing.T) {
	lib := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc-teams.bash"))

	for _, word := range []string{"mkdir", "attended", "--resolved"} {
		for _, line := range strings.Split(lib, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}

			if strings.Contains(line, word) {
				t.Errorf("the library's code mentions %q: %s", word, line)
			}
		}
	}
}

func TestCcStartsTheKitAndClaudeThroughTheSamePaths(t *testing.T) {
	cc := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc"))

	if !strings.Contains(cc, `PATH="/usr/local/share/agent-bus/kit:$PATH" "${CC_TEAMS_CMD[@]}"`) {
		t.Error("cc no longer puts the kit first on PATH for the session")
	}

	// Plain cc is the else branch of the teams test: the line right after the top-level else.
	lines := strings.Split(cc, "\n")
	plain := false

	for i, line := range lines[:len(lines)-1] {
		if line == "else" && lines[i+1] == `    /var/local/claude-code/cc-claude "$@"` {
			plain = true
		}
	}

	if !plain {
		t.Error("plain cc does not start cc-claude as the line after its top-level else")
	}
}
