package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Quick Launch's summary is one screen of every saved default, drawn by ccy-teams (Go); the
// launcher's loop around it, the token question it defers until after the GitHub step, and the
// headless key check run here with the real library and the blocks cut out of the real launcher.

type qsfSummaryWorld struct {
	t           *testing.T
	root, calls string
}

func qsfNewSummaryWorld(t *testing.T) *qsfSummaryWorld {
	t.Helper()

	root := t.TempDir()

	return &qsfSummaryWorld{t: t, root: root, calls: filepath.Join(root, "summary-calls")}
}

const summaryScript = `ccy-teams() { set -- "$SUMMARY_DIR"/*.txt "$@"; [ -e "$1" ] || return 9; echo "$*" >>"$SUMMARY_CALLS"; cat "$1"; rm -f "$1"; }
select_token() { [ -z "${NO_TOKEN_CHOSEN:-}" ] || return 1; SELECTED_TOKEN=/t/new.2030-01-01.token; }
discover_and_select_ssh_keys() { [ -z "${NO_KEY_CHOSEN:-}" ] || return 1; SSH_KEYS=(/keys/id_b); }
NO_BUS_MODE="${NO_BUS_MODE:-false}" TOKEN_DIR=/t LAST_TOKEN=old LAST_SSH_KEYS=/keys/id_a LAST_NETWORK=net
quick_team=1@a quick_roles=a=worker
ccy_launch_summary
printf "token=%s keys=%s net=%s team=%s roles=%s" "$LAST_TOKEN" "$LAST_SSH_KEYS" "$LAST_NETWORK" "$quick_team" "$quick_roles"
printf "left=%s|%s" "${SELECTED_TOKEN:-}" "${SSH_KEYS[*]:-}" >&2
`

// replies writes each reply as the next answer of ccy-teams launch-summary.
func (w *qsfSummaryWorld) replies(replies ...string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, "summary-replies")
	if err := os.RemoveAll(dir); err != nil {
		w.t.Fatal(err)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	for i, r := range replies {
		name := filepath.Join(dir, string(rune('1'+i))+".txt")
		if err := rootfs.WriteFile(name, []byte(strings.NewReplacer(`\t`, "\t", `\n`, "\n").Replace(r)), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := os.RemoveAll(w.calls); err != nil {
		w.t.Fatal(err)
	}

	return dir
}

// run is the summary shown with ccy-teams answering each call with the next reply, the token and
// key questions stubbed; it returns the choices the summary leaves.
func (w *qsfSummaryWorld) run(given string, replies ...string) bashResult {
	w.t.Helper()

	dir := w.replies(replies...)

	return runLibIn(w.t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=" + given}, []string{"launch-summary"}, summaryScript)
}

func TestTheSummaryLoopAsksOneQuestionAtATimeAndShowsItAgain(t *testing.T) {
	w := qsfNewSummaryWorld(t)
	worker := `TEAMS\t1@a\nROLES\ta=worker\nASK\t`

	for name, tc := range map[string]struct {
		given   string
		replies []string
		want    string
	}{
		"accepting it keeps every default and takes its teams and roles":   {"false", []string{`TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n`}, "token=old keys=/keys/id_a net=net team=2@a roles=a=coordinator"},
		"a token line asks the token question and shows the summary again": {"false", []string{worker + `token\n`, `TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n`}, "token=new keys=/keys/id_a net=net team=2@a roles=a=coordinator"},
		"a key line asks the key question and shows the summary again":     {"false", []string{worker + `ssh\n`, worker + `none\n`}, "token=old keys=/keys/id_b net=net team=1@a roles=a=worker"},
		"a network line clears the network, asked at its own step":         {"false", []string{worker + `network\n`}, "token=old keys=/keys/id_a net= team=1@a roles=a=worker"},
		"with --teams given the teams are skipped and left as they were":   {"true", []string{`TEAMS\t\nROLES\t\nASK\tnone\n`}, "token=old keys=/keys/id_a net=net team=1@a roles=a=worker"},
	} {
		if got := w.run(tc.given, tc.replies...).stdout; got != tc.want {
			t.Errorf("summary: %s:\n got %q\nwant %q", name, got, tc.want)
		}
	}

	w.run("true", `TEAMS\t\nROLES\t\nASK\tnone\n`)

	calls := fileText(t, w.calls)
	if !strings.Contains(calls, "--skip-teams") || !strings.Contains(calls, "--type=podman --token=old --ssh=/keys/id_a --network=net --teams=1@a --roles=a=worker") {
		t.Errorf("the call says it skips the teams and carries the saved defaults as arguments: %q", calls)
	}

	if res := w.run("false", ""); res.code != 0 || res.stdout != "" {
		t.Errorf("leaving the summary (nothing printed) ends the launch quietly: exit %d, stdout %q", res.code, res.stdout)
	}
}

func TestATokenNotChosenLeavesTheSavedOne(t *testing.T) {
	w := qsfNewSummaryWorld(t)
	dir := w.replies(`TEAMS\t1@a\nROLES\ta=worker\nASK\ttoken\n`, `TEAMS\t1@a\nROLES\ta=worker\nASK\tnone\n`)

	res := runLibIn(t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=false", "NO_TOKEN_CHOSEN=1"}, []string{"launch-summary"}, summaryScript)
	if !strings.HasPrefix(res.stdout, "token=old ") || !strings.Contains(res.stderr, "No token chosen: the saved choice stays.") {
		t.Errorf("a token menu left without a choice keeps the saved token and says so: %q %q", res.stdout, res.stderr)
	}
}

// pick answers the summary's token menu with answer: ASK token, then none. With ghDone the GitHub
// step has been made and create_token is a stub that logs its arguments.
func (w *qsfSummaryWorld) pick(tokens, answer string, ghDone bool) bashResult {
	w.t.Helper()

	dir := w.replies(`ASK\ttoken\n`, `ASK\tnone\n`)
	env := []string{"SUMMARY_DIR=" + dir, "TOKENS=" + tokens, "GH_DONE="}

	if ghDone {
		env = append(env, "GH_DONE=true")
	}

	script := `ccy-teams() { set -- "$SUMMARY_DIR"/*.txt; cat "$1"; rm -f "$1"; }
ccy_token_usable() { :; }
[ -z "$GH_DONE" ] || create_token() { echo "create_token $*" >&2; CREATED_TOKEN_FILE="$2/made.2099-01-01.token"; }
CCY_GITHUB_STEP_DONE="$GH_DONE" GH_TOKEN="${GH_DONE:+gh-placeholder}" IMAGE_NAME=img TEAMS_GIVEN=true
NO_BUS_MODE=false TOKEN_DIR="$TOKENS" LAST_TOKEN=fresh LAST_SSH_KEYS="" LAST_NETWORK="" quick_team="" quick_roles=""
ccy_launch_summary >&2
printf "token=%s request=%s" "$LAST_TOKEN" "${CCY_TOKEN_REQUEST:-}"
`

	return runLibStdin(w.t, w.root, env, []string{"common-pure", "token-management", "launch-summary"}, script, answer+"\n")
}

// A pick in the summary leaves nothing selected behind for the launch's own steps, a key menu that
// is left ends the launch, a summary that fails ends it with its status, and --no-bus alone decides
// the teams as --teams does.
func TestThePicksLeaveNothingSelectedAndAFailedStepEndsTheLaunch(t *testing.T) {
	w := qsfNewSummaryWorld(t)
	asking := `TEAMS\t1@a\nROLES\ta=worker\nASK\t`

	for _, ask := range []string{"token", "ssh"} {
		res := w.run("false", asking+ask+`\n`, asking+`none\n`)
		if !strings.HasSuffix(res.stderr, "left=|") {
			t.Errorf("after a %s pick the selection is still held: %q", ask, res.stderr)
		}
	}

	dir := w.replies(asking+`ssh\n`, asking+`none\n`)

	res := runLibIn(t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=false", "NO_KEY_CHOSEN=1"}, []string{"launch-summary"}, summaryScript)
	if res.code != 1 || res.stdout != "" {
		t.Errorf("a key menu left without a key ends the launch with 1 and no choices: exit %d %q", res.code, res.stdout)
	}

	if res := w.run("false"); res.code != 9 || res.stdout != "" {
		t.Errorf("a launch-summary that fails ends the launch with its own status: exit %d %q", res.code, res.stdout)
	}

	dir = w.replies(`TEAMS\t\nROLES\t\nASK\tnone\n`)

	res = runLibIn(t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=false", "NO_BUS_MODE=true"}, []string{"launch-summary"}, summaryScript)
	if !strings.Contains(fileText(t, w.calls), "--skip-teams") || !strings.Contains(res.stdout, "team=1@a roles=a=worker") {
		t.Errorf("--no-bus alone skips the teams and leaves them as they were: %q %q", fileText(t, w.calls), res.stdout)
	}
}
