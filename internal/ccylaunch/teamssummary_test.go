package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports the Quick Launch summary layer of scripts/test-ccy-teams.bash of fedora-desktop: the loop
// around ccy-teams launch-summary (Go draws the screen), and the token a person renews or creates
// there, which is made only after the launch's GitHub step.

const (
	summaryLoopScript = `. "$QUICK_LIBS/launch-summary.bash"
ccy-teams() { set -- "$SUMMARY_DIR"/*.txt "$@"; [ -e "$1" ] || return 9; echo "$*" >>"$SUMMARY_CALLS"; cat "$1"; rm -f "$1"; }
select_token() { SELECTED_TOKEN=/t/new.2030-01-01.token; }
discover_and_select_ssh_keys() { SSH_KEYS=(/keys/id_b); }
NO_BUS_MODE=false TOKEN_DIR=/t LAST_TOKEN=old LAST_SSH_KEYS=/keys/id_a LAST_NETWORK=net
quick_team=1@a quick_roles=a=worker
ccy_launch_summary
printf "token=%s keys=%s net=%s team=%s roles=%s" "$LAST_TOKEN" "$LAST_SSH_KEYS" "$LAST_NETWORK" "$quick_team" "$quick_roles"
`
	summaryPickScript = `. "$QUICK_LIBS/common-pure.bash" && . "$QUICK_LIBS/token-management.bash" && . "$QUICK_LIBS/launch-summary.bash"
ccy-teams() { set -- "$SUMMARY_DIR"/*.txt; cat "$1"; rm -f "$1"; }
ccy_token_usable() { :; }
[ -z "$GH_DONE" ] || create_token() { echo "create_token $*" >&2; CREATED_TOKEN_FILE="$2/made.2099-01-01.token"; }
CCY_GITHUB_STEP_DONE="$GH_DONE" GH_TOKEN="${GH_DONE:+gh-placeholder}" IMAGE_NAME=img TEAMS_GIVEN=true
NO_BUS_MODE=false TOKEN_DIR="$TOKENS" LAST_TOKEN=fresh LAST_SSH_KEYS="" LAST_NETWORK="" quick_team="" quick_roles=""
ccy_launch_summary >&2
printf "token=%s request=%s" "$LAST_TOKEN" "${CCY_TOKEN_REQUEST:-}"
`
	deferredMakeScript = `create_token() { echo "create_token $*" >&2; CREATED_TOKEN_FILE="$MADE"; }
post_create_token_exit() { echo "post_create_token_exit"; exit 1; }
CCY_TOKEN_REQUEST="$REQ" TOKEN_DIR=/t GH_TOKEN=gh IMAGE_NAME=img SPECIFIED_TOKEN=stale
. "$BLOCK"
echo "launch with $SPECIFIED_TOKEN"
`
)

type scriptResult struct {
	stdout, stderr string
	code           int
}

type summaryWorld struct {
	*handoffWorld
	replies, calls, tokens string
}

func newSummaryWorld(t *testing.T) *summaryWorld {
	t.Helper()

	w := &summaryWorld{handoffWorld: newHandoffWorld(t)}
	w.replies = filepath.Join(w.scratch, "summary-replies")
	w.calls = filepath.Join(w.scratch, "summary-calls")
	w.tokens = filepath.Join(w.scratch, "summary-tokens")

	if err := os.MkdirAll(w.tokens, 0o700); err != nil {
		t.Fatal(err)
	}

	// One token far from expiry and one long expired.
	for _, name := range []string{"fresh.2099-12-31.token", "stale.2000-01-01.token"} {
		if err := rootfs.WriteFile(filepath.Join(w.tokens, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// setReplies gives ccy-teams the replies, one per call in turn: the text of each call's answer.
func (w *summaryWorld) setReplies(replies ...string) {
	w.t.Helper()

	if err := os.RemoveAll(w.replies); err != nil {
		w.t.Fatal(err)
	}

	if err := os.MkdirAll(w.replies, 0o700); err != nil {
		w.t.Fatal(err)
	}

	if err := rootfs.WriteFile(w.calls, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}

	for i, reply := range replies {
		if err := rootfs.WriteFile(filepath.Join(w.replies, strconv.Itoa(i+1)+".txt"), []byte(reply), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
}

// run runs script in the project with stdin and extra environment.
func (w *summaryWorld) run(script, stdin string, extra ...string) scriptResult {
	w.t.Helper()

	path := filepath.Join(w.scratch, "summary-run.bash")
	if err := rootfs.WriteFile(path, []byte(script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", path)
	cmd.Dir = w.project
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), append([]string{
		"QUICK_LIBS=" + filepath.Join(w.lib, "lib"), "SUMMARY_DIR=" + w.replies, "SUMMARY_CALLS=" + w.calls,
		"TOKENS=" + w.tokens, "GH_DONE=", "TEAMS_GIVEN=false",
	}, extra...)...)

	var out, errOut bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errOut
	result := scriptResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		result.code = exit.ExitCode()
	}

	result.stdout, result.stderr = out.String(), errOut.String()

	return result
}

func (w *summaryWorld) loop(given bool, replies ...string) string {
	w.t.Helper()
	w.setReplies(replies...)

	return w.run(summaryLoopScript, "", "TEAMS_GIVEN="+strconv.FormatBool(given)).stdout
}

// tokenPick is the choices the summary leaves after answer in its token menu, with what it said on stderr.
func (w *summaryWorld) tokenPick(answer, githubDone string) scriptResult {
	w.t.Helper()
	w.setReplies("ASK\ttoken\n", "ASK\tnone\n")

	return w.run(summaryPickScript, answer+"\n", "GH_DONE="+githubDone)
}

func TestQuickSummaryIsALoopAroundCcyTeams(t *testing.T) {
	t.Parallel()
	w := newSummaryWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	want("summary: accepting it keeps every default and takes its teams and roles",
		"token=old keys=/keys/id_a net=net team=2@a roles=a=coordinator",
		w.loop(false, "TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n"))
	want("summary: a token line asks the token question and shows the summary again",
		"token=new keys=/keys/id_a net=net team=2@a roles=a=coordinator",
		w.loop(false, "TEAMS\t1@a\nROLES\ta=worker\nASK\ttoken\n", "TEAMS\t2@a\nROLES\ta=coordinator\nASK\tnone\n"))
	want("summary: a key line asks the key question and shows the summary again",
		"token=old keys=/keys/id_b net=net team=1@a roles=a=worker",
		w.loop(false, "TEAMS\t1@a\nROLES\ta=worker\nASK\tssh\n", "TEAMS\t1@a\nROLES\ta=worker\nASK\tnone\n"))
	want("summary: a network line clears the network, asked at its own step of the launch",
		"token=old keys=/keys/id_a net= team=1@a roles=a=worker",
		w.loop(false, "TEAMS\t1@a\nROLES\ta=worker\nASK\tnetwork\n"))
	want("summary: with --teams given the teams are skipped and left as they were",
		"token=old keys=/keys/id_a net=net team=1@a roles=a=worker",
		w.loop(true, "TEAMS\t\nROLES\t\nASK\tnone\n"))

	calls := fileText(t, w.calls)
	wantTrue("  and the call says so", strings.Contains(calls, "--skip-teams"))
	wantTrue("  the saved defaults are the call's arguments",
		strings.Contains(calls, "--type=podman --token=old --ssh=/keys/id_a --network=net --teams=1@a --roles=a=worker"))

	w.setReplies("")
	want("summary: leaving it (nothing printed) ends the launch quietly", "0", strconv.Itoa(w.run(summaryLoopScript, "").code))
}

func TestQuickSummaryATokenRenewedOrCreatedThereIsMadeAfterTheGitHubStep(t *testing.T) {
	t.Parallel()
	w := newSummaryWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// The hazard: making a token runs a container that needs the GitHub token, which the launch sets at
	// its SSH/GitHub step, after Quick Launch. A renew (rN) or create (0) picked in the summary's token
	// menu stopped on create_token's "internal script error". The real select_token and create_token
	// run here before that step; only the screen and the usage check are stubbed.
	pick := w.tokenPick("r1", "")
	want("summary, renew (r1) before the GitHub step: recorded for after it", "token=stale request=stale", pick.stdout)
	wantTrue("  and no internal error", !strings.Contains(pick.stderr, "internal script error"))

	pick = w.tokenPick("0", "")
	want("summary, create (0) before the GitHub step: recorded for after it", "token=new token request=+new", pick.stdout)
	wantTrue("  and no internal error", !strings.Contains(pick.stderr, "internal script error"))

	w.tokenPick("r1", "")
	want("summary, a valid token picked after a renew: the request is dropped", "token=fresh request=", w.tokenPick("1", "").stdout)

	pick = w.tokenPick("r1", "true")
	want("token menu after the GitHub step: a renew makes the token at once", "token=made request=", pick.stdout)
	wantTrue("  with the token directory, the GitHub token, the image and the token's name",
		strings.Contains(pick.stderr, "create_token "+w.tokens+" gh-placeholder img ccy stale"))
}

func TestQuickTheLaunchMakesTheRecordedTokenAfterTheGitHubStep(t *testing.T) {
	t.Parallel()
	w := newSummaryWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// The launcher's half: after the GitHub step it makes the recorded token and launches with it.
	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	marker := "# A token renew or create chosen before the GitHub step"
	block := marker + between(t, launcher, marker, "\nfi\n") + "\nfi\n"

	wantTrue("the launcher's deferred token step was found", strings.Contains(block, "CCY_TOKEN_REQUEST"))

	blockPath := filepath.Join(w.scratch, "token-request.bash")
	if err := rootfs.WriteFile(blockPath, []byte(block), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(request, made string) string {
		t.Helper()

		result := w.run(deferredMakeScript, "", "BLOCK="+blockPath, "REQ="+request, "MADE="+made)

		return strings.Join(strings.Split(strings.TrimRight(result.stderr+result.stdout, "\n"), "\n"), "|")
	}

	want("  a renew recorded at Quick Launch is made, and the launch goes on with the new token",
		"create_token /t gh img ccy stale|launch with /t/stale.2099-01-01.token", run("stale", "/t/stale.2099-01-01.token"))
	want("  a create recorded at Quick Launch asks the new token's name",
		"create_token /t gh img ccy |launch with /t/new.2099-01-01.token", run("+new", "/t/new.2099-01-01.token"))
	want("  a create cancelled there ends the launch the way the menus do",
		"create_token /t gh img ccy stale|post_create_token_exit", run("stale", ""))
	want("  with nothing recorded nothing is made", "launch with stale", run("", ""))

	lines := strings.Split(launcher, "\n")
	last := func(match func(string) bool) int {
		number := 0

		for i, line := range lines {
			if match(line) {
				number = i + 1
			}
		}

		return number
	}
	built := last(func(s string) bool { return strings.HasPrefix(s, "build_ssh_mounts_and_validate ") })
	done := last(func(s string) bool { return s == `: "${CCY_GITHUB_STEP_DONE:=true}"` })
	request := last(func(s string) bool { return strings.HasPrefix(s, marker) })

	wantTrue("the GitHub step is marked done right after it, and the deferred step comes after that",
		built > 0 && done > built && done <= built+2 && request > done)
	wantTrue("  and a value from the caller's environment is dropped first",
		strings.Contains(launcher, "unset CCY_GITHUB_STEP_DONE CCY_TOKEN_REQUEST"))
}
