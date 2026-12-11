package ccylaunch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Quick Launch's summary is one screen of every saved default, drawn by ccy-teams (Go); the
// launcher's loop around it, the token question it defers until after the GitHub step, and the
// headless key check run here with the real library and the blocks cut out of the real launcher.

// launcherBlock cuts a block out of the launcher: from the line starting with from, up to and
// including the first line equal to end.
func launcherBlock(t *testing.T, from, end string) string {
	t.Helper()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	block := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(from) + `.*?^` + regexp.QuoteMeta(end) + `\n`).FindString(launcher)

	if block == "" {
		t.Fatalf("the launcher has no block from %q to %q", from, end)
	}

	return block
}

type summaryWorld struct {
	t           *testing.T
	root, calls string
}

func newSummaryWorld(t *testing.T) *summaryWorld {
	t.Helper()

	root := t.TempDir()

	return &summaryWorld{t: t, root: root, calls: filepath.Join(root, "summary-calls")}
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
func (w *summaryWorld) replies(replies ...string) string {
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
func (w *summaryWorld) run(given string, replies ...string) bashResult {
	w.t.Helper()

	dir := w.replies(replies...)

	return runLibIn(w.t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=" + given}, []string{"launch-summary"}, summaryScript)
}

func TestTheSummaryLoopAsksOneQuestionAtATimeAndShowsItAgain(t *testing.T) {
	w := newSummaryWorld(t)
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
	w := newSummaryWorld(t)
	dir := w.replies(`TEAMS\t1@a\nROLES\ta=worker\nASK\ttoken\n`, `TEAMS\t1@a\nROLES\ta=worker\nASK\tnone\n`)

	res := runLibIn(t, w.root, []string{"SUMMARY_DIR=" + dir, "SUMMARY_CALLS=" + w.calls, "TEAMS_GIVEN=false", "NO_TOKEN_CHOSEN=1"}, []string{"launch-summary"}, summaryScript)
	if !strings.HasPrefix(res.stdout, "token=old ") || !strings.Contains(res.stderr, "No token chosen: the saved choice stays.") {
		t.Errorf("a token menu left without a choice keeps the saved token and says so: %q %q", res.stdout, res.stderr)
	}
}

// pick answers the summary's token menu with answer: ASK token, then none. With ghDone the GitHub
// step has been made and create_token is a stub that logs its arguments.
func (w *summaryWorld) pick(tokens, answer string, ghDone bool) bashResult {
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

func TestATokenRenewedOrCreatedInTheSummaryIsMadeAfterTheGitHubStep(t *testing.T) {
	w := newSummaryWorld(t)
	tokens := filepath.Join(w.root, "summary-tokens")

	if err := os.MkdirAll(tokens, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{"fresh.2099-01-01.token", "stale.2000-01-01.token"} {
		if err := rootfs.WriteFile(filepath.Join(tokens, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	res := w.pick(tokens, "r1", false)
	if res.stdout != "token=stale request=stale" || strings.Contains(res.stderr, "internal script error") {
		t.Errorf("renew (r1) before the GitHub step is recorded for after it, with no internal error: %q %q", res.stdout, res.stderr)
	}

	res = w.pick(tokens, "0", false)
	if res.stdout != "token=new token request=+new" || strings.Contains(res.stderr, "internal script error") {
		t.Errorf("create (0) before the GitHub step is recorded for after it, with no internal error: %q %q", res.stdout, res.stderr)
	}

	if res = w.pick(tokens, "1", false); res.stdout != "token=fresh request=" {
		t.Errorf("a valid token picked drops the request: %q", res.stdout)
	}

	res = w.pick(tokens, "r1", true)
	if res.stdout != "token=made request=" || !strings.Contains(res.stderr, "create_token "+tokens+" gh-placeholder img ccy stale") {
		t.Errorf("after the GitHub step a renew makes the token at once: %q %q", res.stdout, res.stderr)
	}
}

func TestTheLaunchersDeferredTokenStepMakesTheRecordedToken(t *testing.T) {
	w := newSummaryWorld(t)
	block := launcherBlock(t, "# A token renew or create chosen before the GitHub step", "fi")

	if !strings.Contains(block, "CCY_TOKEN_REQUEST") {
		t.Fatal("the launcher's deferred token step was not found")
	}

	blockFile := filepath.Join(w.root, "token-request.bash")
	if err := rootfs.WriteFile(blockFile, []byte(block), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(request, made string) string {
		t.Helper()

		res := runLibIn(t, w.root, []string{"REQ=" + request, "MADE=" + made, "BLOCK=" + blockFile}, nil, `exec 2>&1
create_token() { echo "create_token $*"; CREATED_TOKEN_FILE="$MADE"; }
post_create_token_exit() { echo "post_create_token_exit"; exit 1; }
CCY_TOKEN_REQUEST="$REQ" TOKEN_DIR=/t GH_TOKEN=gh IMAGE_NAME=img SPECIFIED_TOKEN=stale
. "$BLOCK"
echo "launch with $SPECIFIED_TOKEN"
`)

		return strings.Join(strings.Split(strings.TrimSuffix(res.stdout, "\n"), "\n"), "|")
	}

	same(t, "a renew recorded at Quick Launch is made, and the launch goes on with the new token",
		"create_token /t gh img ccy stale|launch with /t/stale.2099-01-01.token", run("stale", "/t/stale.2099-01-01.token"))
	same(t, "a create recorded at Quick Launch asks the new token's name",
		"create_token /t gh img ccy |launch with /t/new.2099-01-01.token", run("+new", "/t/new.2099-01-01.token"))
	same(t, "a create cancelled there ends the launch the way the menus do", "create_token /t gh img ccy stale|post_create_token_exit", run("stale", ""))
	same(t, "with nothing recorded nothing is made", "launch with stale", run("", ""))

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	build := strings.Index(launcher, "\nbuild_ssh_mounts_and_validate ")
	done := strings.Index(launcher, "\n: \"${CCY_GITHUB_STEP_DONE:=true}\"\n")
	request := strings.Index(launcher, "\n# A token renew or create chosen before the GitHub step")

	if build < 0 || done < build || request < done {
		t.Errorf("the GitHub step is marked done right after it, and the deferred step comes after that (%d, %d, %d)", build, done, request)
	}

	if !strings.Contains(launcher, "unset CCY_GITHUB_STEP_DONE CCY_TOKEN_REQUEST") {
		t.Error("a value from the caller's environment is not dropped first")
	}
}

func TestAHeadlessLaunchRefusesAKeyThatNeedsAPassphrase(t *testing.T) {
	w := newSummaryWorld(t)
	block := launcherBlock(t, "# A headless launch never unlocks an SSH key", "fi")
	blockFile := filepath.Join(w.root, "keys.bash")

	if err := rootfs.WriteFile(blockFile, []byte(block), 0o600); err != nil {
		t.Fatal(err)
	}

	openKey, lockedKey := filepath.Join(w.root, "open_key"), filepath.Join(w.root, "locked_key")
	for path, pass := range map[string]string{openKey: "", lockedKey: "example-passphrase"} {
		ctx, cancel := context.WithTimeout(t.Context(), tokenRunTimeout)

		raw, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-C", "t", "-f", path).CombinedOutput()

		cancel()

		if err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, raw)
		}
	}

	keys := func(headless, key string) bashResult {
		t.Helper()

		return runLibIn(t, w.root, []string{"HEADLESS=" + headless, "KEY=" + key, "BLOCK=" + blockFile}, []string{"common-pure", "ssh-handling", "restart-request"},
			"HEADLESS_MODE=\"$HEADLESS\"; RESTORE_SSH_PASSPHRASE_FILE=\"\"; SSH_KEYS=(\"$KEY\")\n. \"$BLOCK\"; echo ok\n")
	}

	if res := keys("true", openKey); res.code != 0 || res.stdout != "ok\n" {
		t.Errorf("headless, a key with no passphrase is accepted: %d %q %q", res.code, res.stdout, res.stderr)
	}

	if res := keys("true", lockedKey); res.code != 1 || !strings.Contains(res.stderr, "ssh-add") {
		t.Errorf("headless, a key that needs a passphrase is refused naming ssh-add: %d %q", res.code, res.stderr)
	}

	if res := keys("false", lockedKey); res.code != 0 || res.stdout != "ok\n" {
		t.Errorf("interactive, the same key is not this check's business: %d %q", res.code, res.stdout)
	}
}

// A pick in the summary leaves nothing selected behind for the launch's own steps, a key menu that
// is left ends the launch, a summary that fails ends it with its status, and --no-bus alone decides
// the teams as --teams does.
func TestThePicksLeaveNothingSelectedAndAFailedStepEndsTheLaunch(t *testing.T) {
	w := newSummaryWorld(t)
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
