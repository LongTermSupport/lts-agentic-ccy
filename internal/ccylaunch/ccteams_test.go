package ccylaunch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports scripts/test-cc-teams.bash of fedora-desktop: cc's agent team bus library,
// files/var/local/claude-code/cc-teams.bash. cc --teams puts the desktop session in teams as a host
// member; the argument split, the chooser called with the host type, the seats taken as host, the
// launch block, cc's deny rules and the command line are each a property a later edit could lose.
// A fake ccy-teams and agent-bus stand in for the two programs.

const (
	cctFakeAgentBus = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/agent-bus.calls"
case "$1 $2" in
    "seat check") [ -z "${FAKE_CHECK_RC:-}" ] || exit "$FAKE_CHECK_RC"; [ -n "$3" ] || exit 64; printf '%s\n' "$3" ;;
    "seat take")
        IFS=, read -ra refs <<<"$3"
        for ref in "${refs[@]}"; do
            mkdir -p ".claude/ccy/pingbus/seats/${ref#*@}/${ref%@*}"
            printf 'CHANGED\tseat %s\n' "$ref"
        done
        ;;
    *) exit 64 ;;
esac
`
	cctFakeCcyTeams = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/ccy-teams.calls"
case "$1 $2" in
    "choose-teams "*) cat "$FAKE_WORK/chosen"; exit "${FAKE_CHOOSE_RC:-0}" ;;
    "describe-seats --block") printf 'This session is on teams: %s\n' "$3" ;;
    "internal seat-check" | "internal seat-take") verb=${2#seat-}; shift 2; exec agent-bus seat "$verb" "$@" ;;
    *) exit 64 ;;
esac
`
	// cctDriver runs one verb of the library in the way cc does: common-pure.bash and the library
	// sourced, the tmux session name faked (FAKE_SESSION, "" unnamed). It leaves what the library set in
	// $FAKE_WORK/result; a library that ends the shell (exit 0) leaves none. No set -e: every case runs.
	cctDriver = `set -uo pipefail
. "$CCT_LIBS/common-pure.bash"
. "$CCT_LIB"
ccy_tmux_current_session() { printf '%s\n' "${FAKE_SESSION-cc-proj}"; }
CC_TEAMS_CCY_TEAMS="$FAKE_BIN/ccy-teams"
verb=$1
shift
case "$verb" in
split)
    cc_teams_split_args "$@"
    rc=$?
    printf 'given=%s bus=%s list=%s rest=%s rc=%s\n' "$CC_TEAMS_GIVEN" "$CC_TEAMS_BUS" "$CC_TEAMS_LIST" "${CC_TEAMS_REST[*]}" "$rc" >"$FAKE_WORK/result"
    ;;
choose)
    CC_TEAMS_BUS=${CC_BUS:-false} CC_TEAMS_LIST=${CC_LIST-} CC_TEAMS_SEATS=""
    cc_teams_choose
    rc=$?
    printf 'rc=%s seats=%s\n' "$rc" "$CC_TEAMS_SEATS" >"$FAKE_WORK/result"
    ;;
take)
    cd "$CC_CHECKOUT" || exit 70
    CC_TEAMS_SEATS=$CC_SEATS
    cc_teams_take
    printf 'rc=%s\n' "$?" >"$FAKE_WORK/result"
    ;;
prepare)
    cd "$CC_REPO" || exit 70
    CC_TEAMS_BUS=${CC_BUS:-false} CC_TEAMS_LIST=${CC_LIST-} CC_TEAMS_SEATS=""
    cc_teams_prepare "$@"
    rc=$?
    { printf 'rc=%s pid=%s\n' "$rc" "$$"; [ -z "${CC_TEAMS_CMD+x}" ] || printf '%s\n' "${CC_TEAMS_CMD[@]}"; } >"$FAKE_WORK/result"
    ;;
esac
`
)

type cctWorld struct {
	t                                   *testing.T
	dir, bin, work, driver, lib, libs   string
	chosenFile, ccyCalls, busCalls, res string
}

func newCctWorld(t *testing.T) *cctWorld {
	t.Helper()

	w := &cctWorld{t: t, dir: t.TempDir()}
	w.bin, w.work = filepath.Join(w.dir, "bin"), filepath.Join(w.dir, "work")
	w.driver = filepath.Join(w.dir, "driver.bash")
	w.lib = filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc-teams.bash")
	w.libs = filepath.Join(launcherDir(t), "lib")
	w.chosenFile = filepath.Join(w.work, "chosen")
	w.ccyCalls, w.busCalls = filepath.Join(w.work, "ccy-teams.calls"), filepath.Join(w.work, "agent-bus.calls")
	w.res = filepath.Join(w.work, "result")

	for _, dir := range []string{w.bin, w.work} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	for path, text := range map[string]string{
		filepath.Join(w.bin, "agent-bus"): cctFakeAgentBus, filepath.Join(w.bin, "ccy-teams"): cctFakeCcyTeams,
	} {
		w.write(path, text, 0o700)
	}

	w.write(w.driver, cctDriver, 0o600)
	w.reset("")

	return w
}

func (w *cctWorld) write(path, text string, mode os.FileMode) {
	w.t.Helper()

	if err := rootfs.WriteFile(path, []byte(text), mode); err != nil {
		w.t.Fatal(err)
	}
}

// reset empties the call logs and the result and sets what the fake chooser prints.
func (w *cctWorld) reset(chosen string) {
	w.t.Helper()

	for _, path := range []string{w.ccyCalls, w.busCalls} {
		w.write(path, "", 0o600)
	}

	w.write(w.chosenFile, chosen, 0o600)

	if err := os.Remove(w.res); err != nil && !errors.Is(err, os.ErrNotExist) {
		w.t.Fatal(err)
	}
}

func (w *cctWorld) env(extra []string) []string {
	return append(append(os.Environ(), "PATH="+w.bin+":"+os.Getenv("PATH"),
		"FAKE_WORK="+w.work, "FAKE_BIN="+w.bin, "CCT_LIBS="+w.libs, "CCT_LIB="+w.lib), extra...)
}

func (w *cctWorld) run(extra []string, args ...string) scriptResult {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{w.driver}, args...)...)
	cmd.Env = w.env(extra)

	var out, errOut bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errOut
	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		code = exit.ExitCode()
	}

	return scriptResult{stdout: out.String(), stderr: errOut.String(), code: code}
}

// result is what the driver recorded, or "none" when the library ended the shell.
func (w *cctWorld) result() string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(w.res)
	if errors.Is(err, os.ErrNotExist) {
		return "none"
	}

	if err != nil {
		w.t.Fatal(err)
	}

	return strings.TrimSuffix(string(raw), "\n")
}

// calls is a call log's lines joined with |.
func (w *cctWorld) calls(path string) string {
	w.t.Helper()

	return strings.ReplaceAll(strings.TrimSuffix(fileText(w.t, path), "\n"), "\n", "|")
}

// split runs cc_teams_split_args and returns its result line.
func (w *cctWorld) split(extra []string, args ...string) string {
	w.t.Helper()

	w.run(extra, append([]string{"split"}, args...)...)

	return w.result()
}

// rc is the exit status in a result line.
func rc(line string) string {
	_, rest, found := strings.Cut(line, "rc=")
	if !found {
		return "no rc in " + line
	}

	return strings.Fields(rest)[0]
}

func TestCCTeamsTheArgumentsAreSplitAsCcyDoes(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	for _, c := range []struct {
		name, want string
		args       []string
	}{
		{"--teams <team> is taken out", "given=true bus=false list=long-term-support rest=--resume abc rc=0", []string{"--teams", "long-term-support", "--resume", "abc"}},
		{"--teams=<list> takes several teams", "given=true bus=false list=1@dev-team,qa2@other rest=--model x rc=0", []string{"--model", "x", "--teams=1@dev-team,qa2@other"}},
		{"no --teams: nothing given, every argument kept", "given=false bus=false list= rest=--resume rc=0", []string{"--resume"}},
		{"bare --teams at the end is a chooser launch", "given=true bus=false list= rest= rc=0", []string{"--teams"}},
		{"an option where the list belongs means it was left out", "given=true bus=false list= rest=--resume abc rc=0", []string{"--teams", "--resume", "abc"}},
		{"--teams= is a chooser launch too", "given=true bus=false list= rest=--model x rc=0", []string{"--teams=", "--model", "x"}},
		{"--bus is the bus on no team", "given=true bus=true list= rest=--resume abc rc=0", []string{"--bus", "--resume", "abc"}},
		{"--teams alone is not --bus", "given=true bus=false list=1@a rest= rc=0", []string{"--teams", "1@a"}},
	} {
		w.reset("")
		want(c.name, c.want, w.split(nil, c.args...))
	}

	for name, args := range map[string][]string{
		"--teams twice is refused 64":      {"--teams", "a", "--teams", "b"},
		"--bus then --teams is refused 64": {"--bus", "--teams", "1@a"},
	} {
		w.reset("")
		want(name, "64", rc(w.split(nil, args...)))
	}
}

func TestCCTeamsPlainCcJoinsTheOneTeamItsCheckoutHoldsAHostSeatOf(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	w.reset("lts-v2\n")
	want("plain cc joins it, as cc --teams <team>", "given=true bus=false list=lts-v2 rest=--resume abc rc=0", w.split(nil, "--resume", "abc"))
	want("  after asking the chooser which team this checkout holds a host seat of", "choose-teams --type=host --seated", w.calls(w.ccyCalls))

	w.reset("")
	want("with no seat here plain cc joins nothing", "given=false bus=false list= rest=--resume abc rc=0", w.split(nil, "--resume", "abc"))

	w.reset("lts-v2\n")
	want("cc --no-teams joins nothing; claude never sees the flag", "given=false bus=false list= rest=--resume abc rc=0",
		w.split(nil, "--no-teams", "--resume", "abc"))
	want("  and it asks nothing", "", w.calls(w.ccyCalls))

	w.reset("lts-v2\n")
	want("outside ccy's tmux plain cc joins nothing", "given=false bus=false list= rest=--resume abc rc=0",
		w.split([]string{"FAKE_SESSION="}, "--resume", "abc"))
	want("  and asks nothing: a teamchat seat needs its session name", "", w.calls(w.ccyCalls))

	w.reset("lts-v2\n")
	want("a chooser that fails is cc's exit", "1", rc(w.split([]string{"FAKE_CHOOSE_RC=1"}, "--resume", "abc")))
}

// choose runs cc_teams_choose for a list, with the bus flag when bus.
func (w *cctWorld) choose(extra []string, list string, bus bool) (scriptResult, string) {
	w.t.Helper()

	env := append([]string{"CC_LIST=" + list}, extra...)
	if bus {
		env = append(env, "CC_BUS=true")
	}

	out := w.run(env, "choose")

	return out, w.result()
}

func TestCCTeamsTheChooserIsAskedAsHostAndTheSeatCheckChecksTheList(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	w.reset("1@dev-team,2@other\n")

	out, got := w.choose(nil, "dev-team", false)
	want("the chooser's list is the seats", "rc=0 seats=1@dev-team,2@other", got)
	want("the chooser is asked as host with the list as given, then the seat check",
		"choose-teams --type=host dev-team|internal seat-check 1@dev-team,2@other", w.calls(w.ccyCalls))
	want("agent-bus checks what the chooser printed", "seat check 1@dev-team,2@other", w.calls(w.busCalls))
	want("nothing on stdout", "", out.stdout)

	w.reset("1@dev-team\n")
	w.choose(nil, "", false)
	want("bare --teams passes an empty list", "choose-teams --type=host ", strings.SplitN(w.calls(w.ccyCalls), "|", 2)[0])

	w.reset("")

	out, got = w.choose(nil, "dev-team", false)
	want("leaving the chooser (it printed nothing) ends cc quietly with 0", "none|0|", got+"|"+strconv.Itoa(out.code)+"|"+out.stdout)

	w.reset("1@x\n")
	_, got = w.choose([]string{"FAKE_CHOOSE_RC=1"}, "dev-team", false)
	want("a declined consent or a failed chooser is cc's exit", "1", rc(got))

	w.reset("1@dev-team\n")
	w.choose(nil, "1@dev-team", false)
	want("the chooser is always asked, a full list included (Go decides)", "choose-teams --type=host 1@dev-team", strings.SplitN(w.calls(w.ccyCalls), "|", 2)[0])
	want("no --resolved branch: agent-bus checks what the chooser printed", "seat check 1@dev-team", w.calls(w.busCalls))

	w.reset("1@dev-team\n")
	_, got = w.choose([]string{"FAKE_CHOOSE_RC=78"}, "1@dev-team", false)
	want("the chooser refusing for want of a terminal (78) is cc's exit, agent-bus never called", "78|", rc(got)+"|"+w.calls(w.busCalls))

	w.reset("1@dev-team\n")
	_, got = w.choose([]string{"FAKE_CHECK_RC=64"}, "dev-team", false)
	want("agent-bus refusing the list is cc's exit", "64", rc(got))

	wantTrue("the library has no attended or --resolved branch left", !regexp.MustCompile(`attended|resolved`).MatchString(fileText(t, w.lib)))
}

func TestCCTeamsBusAsksOnlyTheConsentAndMakesNoSeat(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	w.reset("")

	_, got := w.choose(nil, "", true)
	want("--bus asks the chooser only the consent, with the list (none)", "rc=0 seats=|choose-teams --type=host --bus ", got+"|"+w.calls(w.ccyCalls))
	want("--bus makes no seat and checks none", "", w.calls(w.busCalls))

	w.reset("")

	_, got = w.choose([]string{"FAKE_CHOOSE_RC=1"}, "", true)
	want("--bus with a declined consent is cc's exit", "1", rc(got))
}

func TestCCTeamsTheSeatsAreTakenAsHostAndTheBlockIsShownOnStderr(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	checkout := filepath.Join(w.dir, "checkout")
	if err := os.MkdirAll(checkout, 0o700); err != nil {
		t.Fatal(err)
	}

	w.reset("")

	out := w.run([]string{"CC_CHECKOUT=" + checkout, "CC_SEATS=2@dev-team,1@other"}, "take")
	want("take names every seat and the host type", "seat take 2@dev-team,1@other --type=host", w.calls(w.busCalls))

	for _, seat := range []string{"dev-team/2", "other/1"} {
		_, err := os.Stat(filepath.Join(checkout, ".claude", "ccy", "pingbus", "seats", filepath.FromSlash(seat)))
		wantTrue("the seat "+seat+" exists", err == nil)
	}

	wantTrue("the launch block is asked for the seats", slices.Contains(strings.Split(w.calls(w.ccyCalls), "|"), "describe-seats --block 2@dev-team,1@other"))
	want("the block and take's report go to stderr, none to stdout", "", out.stdout)
	wantTrue("the block is on stderr", strings.Contains(out.stderr, "This session is on teams: 2@dev-team,1@other"))
	wantTrue("no sentence naming the handles is made: the teams may change", !strings.Contains(w.calls(w.ccyCalls), "--sentence"))
}

// clientList is the one list of Matrix clients, as the deny rules are built from it.
type clientList struct {
	Clients []struct {
		AppID  string `json:"app_id"`
		Native []struct {
			Parent   string `json:"parent"`
			Name     string `json:"name"`
			Profiles bool   `json:"profiles"`
		} `json:"native"`
	} `json:"clients"`
}

// expectedDeny is every rule cc's settings file must deny: the file tools every listed client's
// folders and the keyring, and Bash the plain routes to them. A deny rule matches command text, so it
// stops the plain routes and not a determined one; the consent and the docs say so.
func expectedDeny(list clientList) []string {
	paths := []string{}
	bash := []string{"Bash(*secret-tool*)", "Bash(*keyring*)", "Bash(*freedesktop.Secret*)", "Bash(*freedesktop" + "." + "secrets*)"}

	for _, client := range list.Clients {
		paths = append(paths, ".var/app/"+client.AppID+"/**")
		bash = append(bash, "Bash(*"+client.AppID+"*)")

		for _, native := range client.Native {
			paths = append(paths, native.Parent+"/"+native.Name+"/**")
			bash = append(bash, "Bash(*"+native.Parent+"/"+native.Name+"*)")

			if native.Profiles {
				paths = append(paths, native.Parent+"/"+native.Name+"-*/**")
			}
		}
	}

	paths = append(paths, ".local/share/keyrings/**")

	var rules []string

	for _, path := range paths {
		rules = append(rules, "Read(~/"+path+")", "Edit(~/"+path+")")
	}

	rules = append(rules, bash...)
	rules = append(rules, "Bash(*IndexedDB*)", "Bash(*Local Storage*)", "Edit(~/.config/pingbus/**)")

	return rules
}

func TestCCTeamsTheDenyFileDeniesEveryMatrixClientsFoldersAndTheKeyring(t *testing.T) {
	t.Parallel()

	wantTrue := newWantTrue(t)

	var list clientList
	if err := json.Unmarshal([]byte(fileText(t, filepath.Join(modroot.Dir(t), "matrixclients", "clients.json"))), &list); err != nil {
		t.Fatal(err)
	}

	wantTrue("the Matrix client list names Element, Nheko and Lightning", len(list.Clients) == 3)

	var settings struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}

	denyFile := filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc-teams-settings.json")
	if err := json.Unmarshal([]byte(fileText(t, denyFile)), &settings); err != nil {
		t.Fatal(err)
	}

	for _, rule := range expectedDeny(list) {
		wantTrue("deny "+rule, slices.Contains(settings.Permissions.Deny, rule))
	}
}

func TestCCTeamsTheLibraryMakesNoDirectoryAndNamesTheConsentRecordTheChooserWrites(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	library := fileText(t, w.lib)
	want("the library makes no .claude/ccy/ itself: the chooser does, once the consent is given", "0", countOf(library, `mkdir`))

	consent := fileText(t, filepath.Join(modroot.Dir(t), "internal", "teams", "chooser", "consent.go"))
	dir := regexp.MustCompile(`acceptedDir\s*=\s*"([^"]+)"`).FindStringSubmatch(consent)
	file := regexp.MustCompile(`acceptedFile\s*=\s*"([^"]+)"`).FindStringSubmatch(consent)

	if dir == nil || file == nil {
		t.Fatal("the chooser's consent record path was not found")
	}

	want("cc's header and the chooser name one acceptance record", "1", countOf(library, regexp.QuoteMeta("~/"+dir[1]+"/"+file[1])))
}

func TestCCTeamsPlainCcStartsCcClaudeAndTeamsPutTheKitFirstOnPath(t *testing.T) {
	t.Parallel()

	cc := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc"))
	wantTrue := newWantTrue(t)

	lines := strings.Split(cc, "\n")
	plain := false

	for i, line := range lines[:len(lines)-1] {
		if line == "else" && lines[i+1] == `    /var/local/claude-code/cc-claude "$@"` {
			plain = true
		}
	}

	wantTrue("plain cc starts the same cc-claude, so both paths get the window", plain)
	wantTrue("cc puts the kit first on PATH so the hook runs the kit's pingbus",
		strings.Contains(cc, `PATH="/usr/local/share/agent-bus/kit:$PATH"`))
}

// gitInit makes an empty repository in dir.
func (w *cctWorld) gitInit(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	if raw, err := exec.CommandContext(ctx, "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		w.t.Fatalf("git init: %v\n%s", err, raw)
	}

	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		w.t.Fatal(err)
	}

	return resolved
}

// prepare runs cc_teams_prepare in repo with a private directory tmp.
func (w *cctWorld) prepare(repo string, extra []string, args ...string) scriptResult {
	w.t.Helper()

	tmp := filepath.Join(w.dir, "prep-tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		w.t.Fatal(err)
	}

	return w.run(append([]string{"CC_REPO=" + repo}, extra...), append([]string{"prepare", tmp}, args...)...)
}

func TestCCTeamsPrepareRunsTheChooserTheTakeTheBlockThenBuildsTheCommand(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	repo := w.gitInit("prep-repo")

	w.reset("1@dev-team\n")

	out := w.prepare(repo, nil, "--resume", "x")
	result := strings.Split(w.result(), "\n")
	pid := strings.TrimPrefix(strings.Fields(result[0])[1], "pid=")

	want("prepare succeeds", "rc=0", strings.Fields(result[0])[0])
	want("chooser first, then the seat check, then take, then the block",
		"choose-teams --type=host |internal seat-check 1@dev-team|internal seat-take 1@dev-team --type=host|describe-seats --block 1@dev-team", w.calls(w.ccyCalls))
	want("agent-bus saw check then take", "seat check 1@dev-team|seat take 1@dev-team --type=host", w.calls(w.busCalls))

	_, err := os.Stat(filepath.Join(repo, ".claude", "ccy", "pingbus", "seats", "dev-team", "1"))
	wantTrue("the seat exists", err == nil)

	tmp := filepath.Join(w.dir, "prep-tmp")
	want("the command is cc-run with the session, cc's pid, the seats and the claude arguments",
		filepath.Join(w.bin, "ccy-teams")+"|internal|cc-run|"+tmp+"|"+repo+"|cc-proj|"+pid+"|1@dev-team|false|--|--resume|x",
		strings.Join(result[1:], "|"))
	want("prepare says nothing on stdout", "", out.stdout)
}

func TestCCTeamsADeclinedConsentStopsPrepareBeforeAnySeatOrDirectoryIsMade(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	repo := w.gitInit("declined-repo")

	w.reset("1@dev-team\n")
	w.prepare(repo, []string{"FAKE_CHOOSE_RC=1"})

	want("a declined consent stops prepare (1) before any seat is taken", "1|", strings.Fields(w.result())[0][3:]+"|"+w.calls(w.busCalls))

	_, err := os.Stat(filepath.Join(repo, ".claude", "ccy"))
	want("a declined consent makes nothing in the checkout, not even .claude/ccy/", "no", map[bool]string{true: "no", false: "yes"}[errors.Is(err, os.ErrNotExist)])
}

func TestCCTeamsBusPrepareAsksTheConsentAndTakesNoSeat(t *testing.T) {
	t.Parallel()

	w := newCctWorld(t)
	want := newWant(t)

	repo := w.gitInit("bus-repo")

	w.reset("")
	w.prepare(repo, []string{"CC_BUS=true"})

	want("--bus: the consent, no seat (cc-run writes the membership on no team)", "rc=0|choose-teams --type=host --bus |",
		strings.Fields(w.result())[0]+"|"+w.calls(w.ccyCalls)+"|"+w.calls(w.busCalls))
}
