package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// libraryPrelude sources the real libraries a token mode runs on. The bash child's reads are
// invisible to Go's test cache, so newTokenWorld registers each file with it.
const libraryPrelude = `set -uo pipefail
: "${GH_TOKEN:=}" "${IMAGE_NAME:=}"
for f in common-pure token-management unattended-stop token-usable container-limits; do
    source "$LIB/$f.bash"
done
SELECTED_TOKEN=""
`

// placeholderToken is what a fixture token file holds: only the file's NAME is ever read by the
// selection, so no real token is involved.
const placeholderToken = "placeholder-not-a-real-token\n"

type tokenWorld struct {
	t    *testing.T
	root string
	lib  string
}

func newTokenWorld(t *testing.T) *tokenWorld {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib")

	for _, f := range []string{"common-pure", "token-management", "unattended-stop", "token-usable", "container-limits"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	return &tokenWorld{t: t, root: t.TempDir(), lib: lib}
}

// day is the date n days from today, asked of date(1) as the libraries ask it, counted from noon so
// a clock change cannot move it.
func day(t *testing.T, n int) string {
	t.Helper()

	// A signed count would read as a timezone offset: a past day is "ago", a future one unsigned.
	when := fmt.Sprintf("12:00 %d days", n)
	if n < 0 {
		when = fmt.Sprintf("12:00 %d days ago", -n)
	}

	out, err := exec.CommandContext(t.Context(), "date", "-d", when, "+%Y-%m-%d").Output()
	if err != nil {
		t.Fatalf("date: %v", err)
	}

	return strings.TrimSpace(string(out))
}

// pool is a token folder holding one placeholder file per name given, as a file name.
func (w *tokenWorld) pool(name string, files ...string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	for _, f := range files {
		if err := rootfs.WriteFile(filepath.Join(dir, f), []byte(placeholderToken), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	return dir
}

// run runs script (after the prelude) from a file, with stdin as given and the environment extended
// by env. A run that does not end in time is an unbounded loop, and fails the test.
func (w *tokenWorld) run(script, stdin string, env []string, args ...string) bashResult {
	w.t.Helper()

	file := filepath.Join(w.root, "script.bash")
	if err := rootfs.WriteFile(file, []byte(libraryPrelude+script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{file}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), append([]string{"LIB=" + w.lib, "HEADLESS_MODE=false"}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the run did not end in %s: an unbounded loop\nstdout %q", testbound.Wait, out.String())
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

type selection struct {
	rc       int
	selected string
	said     string
}

var selectionLine = regexp.MustCompile(`(?m)^rc=(\d+) sel=\[(.*)\]$`)

// selectToken runs select_token on pool in mode with input on stdin, and reads back its status and
// SELECTED_TOKEN.
func (w *tokenWorld) selectToken(pool, mode, input string) selection {
	w.t.Helper()

	got := w.run(`select_token "$1" "$2"
echo "rc=$? sel=[$SELECTED_TOKEN]"
`, input, nil, pool, mode)

	m := selectionLine.FindStringSubmatch(got.stdout)
	if m == nil {
		w.t.Fatalf("select_token did not return: exit %d, stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}

	rc, err := strconv.Atoi(m[1])
	if err != nil {
		w.t.Fatal(err)
	}

	return selection{rc: rc, selected: m[2], said: got.stdout + got.stderr}
}

func mustSayAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s never said %q:\n%s", what, want, text)
		}
	}
}

// ccy never launches without a named token: a missing folder is a usage error, and a pool that
// yields nothing, empty or all expired, is its own status. Both leave the selection empty.
func TestContainerModeNeverLaunchesWithoutANamedToken(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	empty := w.pool("empty")
	expired := w.pool("expired", "stale."+day(t, -1)+".token")

	for name, c := range map[string]struct {
		pool string
		want int
	}{
		"missing token folder": {filepath.Join(w.root, "absent"), 1},
		"empty pool":           {empty, 3},
		"expired tokens only":  {expired, 3},
	} {
		got := w.selectToken(c.pool, "container", "")
		if got.rc != c.want || got.selected != "" {
			t.Errorf("%s: status %d selection %q, want %d and none", name, got.rc, got.selected, c.want)
		}
	}

	got := w.selectToken(expired, "container", "")
	mustSayAll(t, "the expired list", got.said, "Found 1 expired token(s)", "stale (expired: "+day(t, -1)+")")

	if strings.Contains(got.said, "renew with: ccy --create-token") {
		t.Errorf("container mode points at --create-token, which only host mode needs:\n%s", got.said)
	}
}

// Only a pool with nothing in it falls through to the Desktop account, said once. A pool whose tokens
// all lapsed must refuse: falling through would sign the person in as a different account silently.
func TestHostModeFallsToDesktopOnlyWhereThePoolIsGenuinelyEmpty(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	for name, pool := range map[string]string{
		"missing token folder": filepath.Join(w.root, "absent"),
		"empty pool":           w.pool("empty"),
	} {
		got := w.selectToken(pool, "host", "")
		if got.rc != 0 || got.selected != "" {
			t.Errorf("%s: status %d selection %q, want 0 and none", name, got.rc, got.selected)
		}

		mustSayAll(t, name, got.said, "No tokens available — using Desktop", "Token pool: "+pool+" (empty or missing)")
	}

	expired := w.pool("expired", "stale."+day(t, -1)+".token")
	got := w.selectToken(expired, "host", "")

	if got.rc != 3 || got.selected != "" {
		t.Fatalf("expired tokens only: status %d selection %q, want 3 and none", got.rc, got.selected)
	}

	mustSayAll(t, "the refusal", got.said, "stale (expired: "+day(t, -1)+") — renew with: ccy --create-token")

	if strings.Contains(got.said, "using Desktop") {
		t.Errorf("a pool of lapsed tokens was offered the Desktop account:\n%s", got.said)
	}
}

// The menu ends: end of input cancels, and invalid answers are bounded. Each case also names the
// message of the mechanism that fired, because the retry cap alone ends an end-of-input run too.
func TestTheMenuEndsOnEndOfInputAndAfterBoundedRetries(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	pool := w.pool("valid", "fresh."+day(t, 365)+".token")
	fresh := filepath.Join(pool, "fresh."+day(t, 365)+".token")

	for name, c := range map[string]struct {
		mode     string
		input    string
		want     int
		said     string
		selected string
	}{
		"end of input cancels":   {"host", "", 2, "Cancelled", ""},
		"runaway invalid input":  {"host", "9\n9\n9\n9\n9\n9\n", 2, "Giving up after 3 invalid selections", ""},
		"empty answers count":    {"host", "\n\n\n\n", 2, "Invalid selection: (empty)", ""},
		"a valid pick selects":   {"host", "1\n", 0, "Selected token: fresh (expires: ", fresh},
		"the Desktop keypress":   {"host", "d\n", 0, "Using Desktop", ""},
		"two bad then a good":    {"host", "x\n0\n1\n", 0, "Selected token: fresh", fresh},
		"container has no d key": {"container", "d\nd\nd\n", 2, "Invalid selection: d", ""},
	} {
		got := w.selectToken(pool, c.mode, c.input)
		if got.rc != c.want || got.selected != c.selected {
			t.Errorf("%s: status %d selection %q, want %d and %q\n%s", name, got.rc, got.selected, c.want, c.selected, got.said)
		}

		mustSayAll(t, name, got.said, c.said)
	}

	two := w.pool("two", "alpha."+day(t, 365)+".token", "beta."+day(t, 365)+".token")
	if got := w.selectToken(two, "host", "0\n1\n"); got.rc != 0 || got.selected != filepath.Join(two, "alpha."+day(t, 365)+".token") {
		t.Errorf("0 is no token: status %d selection %q, want the first token after a refused 0\n%s", got.rc, got.selected, got.said)
	}

	host := w.selectToken(pool, "host", "x\n")
	mustSayAll(t, "the host menu", host.said, "Claude Code Token Selection for cc", "d) Desktop", "Please enter one of: 1-1, d, u")

	container := w.selectToken(pool, "container", "x\n")
	mustSayAll(t, "the container menu", container.said, "Token Selection for YOLO Mode", "0) Create new token", "Please enter one of: 0-1, u")
}

// A usage mode that is not container or host is a usage error, never a verdict on the pool.
func TestAnInvalidModeIsAUsageError(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	got := w.selectToken(w.pool("valid", "fresh."+day(t, 365)+".token"), "nonsense", "")

	if got.rc != 1 || got.selected != "" {
		t.Fatalf("status %d selection %q, want 1 and none", got.rc, got.selected)
	}

	mustSayAll(t, "select_token", got.said, "select_token: invalid mode 'nonsense' (expected 'container' or 'host')")
}

// stubUsabilityCheck stands for the Go command _ccy-token-usable: STUB_USED_UP names the token it calls
// used up, STUB_EXIT forces its exit, and each call is recorded.
const stubUsabilityCheck = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_CALLS"
mark=false
[ "$1" = --mark ] && mark=true && shift
[ "$1" = -- ] && shift
name="${1##*/}" && name="${name%%.*}"
[ -z "${STUB_EXIT:-}" ] || exit "$STUB_EXIT"
[ "$name" = "${STUB_USED_UP:-}" ] || exit 0
if [ "$mark" = true ]; then
    echo "   ✗ no usage left: STUB-WINDOW"
    exit 0
fi
echo "✗ No usage left on token $name: STUB-WINDOW" >&2
exit 3
`

type usableCase struct {
	name     string
	path     string
	attended bool
	input    string
	want     int
	env      string
	says     []string
}

func attendedEnv(attended bool) string {
	if attended {
		return "ATTENDED=yes"
	}

	return "ATTENDED=no"
}

func TestAContainerTokenWithNoUsageLeftIsRefused(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	pool := w.pool("two", "alpha."+day(t, 365)+".token", "beta."+day(t, 365)+".token")
	bin := filepath.Join(w.root, "bin")

	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(bin, "_ccy-token-usable"), []byte(stubUsabilityCheck), 0o755); err != nil {
		t.Fatal(err)
	}

	stubPath := bin + ":" + os.Getenv("PATH")
	// Not installed: the distribution's directories only, where no play installs the check.
	noUsable := "/usr/bin:/bin"
	alpha := filepath.Join(pool, "alpha."+day(t, 365)+".token")
	beta := filepath.Join(pool, "beta."+day(t, 365)+".token")
	calls := filepath.Join(w.root, "calls")

	for _, c := range []usableCase{
		{
			"used up: refused, marked, another chosen", stubPath, true, "1\n2\n", 0, "STUB_USED_UP=alpha",
			[]string{
				"✗ No usage left on token alpha: STUB-WINDOW", "alpha   expires", "✗ no usage left: STUB-WINDOW",
				"Selected token: beta", "SELECTED=[" + beta + "]", "--mark -- " + pool + "/alpha",
			},
		},
		{
			"usage left: chosen at once", stubPath, true, "1\n", 0, "STUB_USED_UP=none",
			[]string{"Selected token: alpha", "-- " + alpha},
		},
		{
			"only used-up picks: bounded", stubPath, true, "1\n1\n1\n1\n", 2, "STUB_USED_UP=alpha",
			[]string{"Giving up after 3 invalid selections", "SELECTED=[]"},
		},
		{
			"used up, nobody to choose: stops with 88", stubPath, false, "1\n", 88, "STUB_USED_UP=alpha",
			[]string{"Nobody is here to choose another token"},
		},
		{
			"the check fails: stops, naming it", stubPath, true, "1\n", 1, "STUB_EXIT=2",
			[]string{"_ccy-token-usable failed (exit 2)"},
		},
		{
			"the check is not installed: stops, naming the play", noUsable, true, "1\n", 1, "STUB_USED_UP=none",
			[]string{"_ccy-token-usable is not installed", "run play-claude-yolo.yml"},
		},
	} {
		if err := rootfs.WriteFile(calls, nil, 0o600); err != nil {
			t.Fatal(err)
		}

		// A person answers where the case says so: ccy_nobody_to_ask is false for them.
		got := w.run(`[ "$ATTENDED" = no ] || ccy_nobody_to_ask() { return 1; }
select_token "$1" container
rc=$?
echo "SELECTED=[$SELECTED_TOKEN]"
exit "$rc"
`, c.input, []string{"PATH=" + c.path, "STUB_CALLS=" + calls, c.env, attendedEnv(c.attended)}, pool)

		if got.code != c.want {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.name, got.code, c.want, got.stdout, got.stderr)

			continue
		}

		mustSayAll(t, c.name, got.stdout+got.stderr+fileText(t, calls), c.says...)
	}

	// Host mode is not gated: the check is never asked, even where it would fail.
	if err := rootfs.WriteFile(calls, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.run(`select_token "$1" host && echo "SELECTED=$SELECTED_TOKEN"
`, "1\n", []string{"PATH=" + stubPath, "STUB_CALLS=" + calls, "STUB_EXIT=2"}, pool)

	if got.code != 0 {
		t.Fatalf("host mode exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}

	mustSayAll(t, "host mode", got.stdout, "Selected token: alpha")

	if ran := fileText(t, calls); ran != "" {
		t.Errorf("host mode ran _ccy-token-usable: %q", ran)
	}
}

// A token mode ends by naming the token it made and how to launch with it, and says so when none was.
func TestATokenModeEndsByNamingTheTokenAndHowToLaunch(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	for name, c := range map[string]struct {
		file, renewing, say string
		want                int
	}{
		"a renewal":    {"/t/work." + day(t, 365) + ".token", "true", "✓ Token work renewed. Launch with it: ccy --token work", 0},
		"a creation":   {"/t/fresh." + day(t, 365) + ".token", "false", "✓ Token fresh created. Launch with it: ccy --token fresh", 0},
		"nothing made": {"", "true", "No token was made.", 1},
	} {
		got := w.run(`CREATED_TOKEN_FILE="$1" ccy_token_mode_done "$2"
`, "", nil, c.file, c.renewing)

		if got.code != c.want || strings.TrimSpace(got.stderr) != c.say || got.stdout != "" {
			t.Errorf("%s: exit %d stdout %q stderr %q, want %d and exactly %q on stderr", name, got.code, got.stdout, got.stderr, c.want, c.say)
		}
	}
}

// A token mode's first line names the token once, and a bad combination ends the launch.
func TestATokenModesFirstLineNamesTheTokenOnce(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	for name, c := range map[string]struct {
		create, renew, token, teams string
		want                        int
		say                         string
	}{
		"renewing names the token": {
			"false", "true", "work", "false", 0,
			"Renewing token work: no session starts; only the SSH key for the GitHub step is asked.",
		},
		"creating says it creates one": {
			"true", "false", "", "false", 0,
			"Creating a token: no session starts; only the SSH key for the GitHub step is asked.",
		},
		"neither is silent":      {"false", "false", "", "false", 0, ""},
		"both is a usage error":  {"true", "true", "x", "false", 64, "make one token and start no session"},
		"with teams is refused":  {"true", "false", "", "true", 64, "no --teams"},
		"a renewal needs a name": {"false", "true", "", "false", 1, "--update-token requires a token name"},
	} {
		got := w.run(`ccy_token_mode_check "$1" "$2" "$3" "$4"
`, "", nil, c.create, c.renew, c.token, c.teams)

		if got.code != c.want || got.stdout != "" || !strings.Contains(got.stderr, c.say) {
			t.Errorf("%s: exit %d stdout %q stderr %q, want %d and %q", name, got.code, got.stdout, got.stderr, c.want, c.say)
		}

		if c.want == 0 && strings.TrimSpace(got.stderr) != c.say {
			t.Errorf("%s: stderr %q, want exactly %q", name, got.stderr, c.say)
		}
	}
}

// With nobody to answer, --create-token ends at the name prompt, and never spins on an empty name.
func TestCreateTokenWithNobodyToAnswerEndsSayingTheInputClosed(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	got := w.run(`set -e
create_token "$1" placeholder-gh claude-yolo:latest ccy '' && ccy_token_mode_done false
`, "", nil, filepath.Join(w.root, "eof-pool"))

	if got.code == 0 {
		t.Fatalf("exit 0, want a stop\n%s%s", got.stdout, got.stderr)
	}

	mustSayAll(t, "create_token", got.stdout+got.stderr, "input closed")

	if n := strings.Count(got.stdout+got.stderr, "cannot be empty"); n != 0 {
		t.Errorf("the end of input was read as %d empty names", n)
	}
}

// The expiry stamp is a guess the selection trusts only up to the day before: a token stamped today
// is already expired, which is how a whole pool lapses on one day.
func TestATokenStampedTodayIsExpired(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	for name, c := range map[string]struct {
		stamp string
		valid bool
	}{
		"yesterday": {day(t, -1), false},
		"today":     {day(t, 0), false},
		"next year": {day(t, 365), true},
	} {
		got := w.run(`if is_token_valid "$1/stamped.$2.token"; then echo valid; else echo expired; fi
`, "", nil, w.root, c.stamp)

		want := "expired"
		if c.valid {
			want = "valid"
		}

		if strings.TrimSpace(got.stdout) != want {
			t.Errorf("%s: %q, want %q", name, got.stdout, want)
		}
	}
}

// The expiry colours follow the same bands: red when unusable, yellow within two weeks, green beyond,
// and plain where the date does not parse.
func TestTheExpiryColoursFollowTheValidityBands(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	pool := w.pool("valid", "fresh."+day(t, 365)+".token", "undated.token")
	red, yellow, green, reset := "\033[31m", "\033[33m", "\033[32m", "\033[0m"

	for name, c := range map[string]struct{ date, want string }{
		"expired is red":               {day(t, -1), red + day(t, -1) + reset},
		"expiring today is red":        {day(t, 0), red + day(t, 0) + reset},
		"1 day left is yellow":         {day(t, 1), yellow + day(t, 1) + reset},
		"14 days left is yellow":       {day(t, 14), yellow + day(t, 14) + reset},
		"15 days left is green":        {day(t, 15), green + day(t, 15) + reset},
		"an unparseable date is plain": {"not-a-date", "not-a-date\n"},
	} {
		got := w.run(`colorize_expiry "$1"`, "", nil, c.date)
		if got.stdout != c.want {
			t.Errorf("%s: %q, want %q", name, got.stdout, c.want)
		}
	}

	label := w.run(`token_expiry_label "$1"; echo "|"; token_expiry_label "$2"`, "", nil,
		filepath.Join(pool, "fresh."+day(t, 365)+".token"), filepath.Join(pool, "undated.token"))

	if want := " (expires: " + green + day(t, 365) + reset + ")|\n"; label.stdout != want {
		t.Errorf("labels %q, want the dated file's coloured expiry, then nothing for the undated one: %q", label.stdout, want)
	}
}

// checkWorld holds the real Go front (--check-token), built once, and a fake engine that answers as
// a case says and records how it was called.
type checkWorld struct {
	*tokenWorld
	front string
}

func newCheckWorld(t *testing.T) *checkWorld {
	t.Helper()

	w := newTokenWorld(t)
	front := filepath.Join(w.root, "check")
	bin := filepath.Join(front, "bin")

	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	const fakeEngine = `#!/usr/bin/env bash
# The posture question every engine call is preceded by: rootless, and not a call of the case.
[ "$1" != info ] || { echo true; exit 0; }
printf '%s\n' "$*" >"$CHECK_DIR/argv"
printf '%s' "${CLAUDE_CODE_OAUTH_TOKEN:-}" >"$CHECK_DIR/env-token"
printf '%s' "$CHECK_STDOUT"
[ -z "$CHECK_STDERR" ] || printf '%s\n' "$CHECK_STDERR" >&2
exit "$CHECK_EXIT"
`

	if err := rootfs.WriteFile(filepath.Join(bin, "podman"), []byte(fakeEngine), 0o755); err != nil {
		t.Fatal(err)
	}

	// The agents slice every ccy container runs in must be installed, or the front refuses the check.
	slice := filepath.Join(front, "config", "systemd", "user")
	if err := os.MkdirAll(slice, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(slice, "agents.slice"), []byte("[Slice]\nMemoryMax=1024M\nMemoryHigh=900M\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return &checkWorld{tokenWorld: w, front: front}
}

// fakeAnswer is what the fake engine answers.
type fakeAnswer struct{ stdout, stderr, exit string }

func (c *checkWorld) env(e fakeAnswer) []string {
	return []string{
		"CHECK_DIR=" + c.front, "CHECK_STDOUT=" + e.stdout, "CHECK_STDERR=" + e.stderr, "CHECK_EXIT=" + e.exit,
		"PATH=" + filepath.Join(c.front, "bin") + ":" + os.Getenv("PATH"), "SCRIPT_DIR=" + c.front, "CONTAINER_ENGINE=podman",
		"XDG_CONFIG_HOME=" + filepath.Join(c.front, "config"),
	}
}

// fixtureToken builds the fixture without writing a token-shaped literal into the source.
func fixtureToken() string { return "sk-ant-oat01-" + strings.Repeat("x", 90) }

// validate_token reads the front's verdict: 3 alone is the API refusing a token; any other failure
// is a check that did not happen, with its cause said, never an invalid token. The token reaches the
// engine by name in its environment, never in an argument.
func TestValidateTokenNeverReadsAnUnrunCheckAsInvalid(t *testing.T) {
	t.Parallel()

	c := newCheckWorld(t)
	token := "placeholder_not-a-real-token"

	for name, k := range map[string]struct {
		e    fakeAnswer
		want int
		word string
	}{
		"a token the API accepts": {fakeAnswer{"200", "", "0"}, 0, ""},
		"a token the API refuses": {fakeAnswer{"401", "", "0"}, 3, "refused the token"},
		"an unreachable API": {
			fakeAnswer{"", "curl: (6) Could not resolve host: api.anthropic.com", "6"},
			1, "Could not resolve host",
		},
		"a missing image":   {fakeAnswer{"", "Error: claude-yolo:latest: image not known", "125"}, 1, "is not built"},
		"an engine failure": {fakeAnswer{"", "Error: cannot connect to Podman", "125"}, 1, "cannot connect"},
	} {
		got := c.run(`validate_token "$1" claude-yolo:latest 2>&1 >/dev/null`, "", c.env(k.e), token)

		if got.code != k.want || !strings.Contains(got.stdout+got.stderr, k.word) {
			t.Errorf("%s: exit %d output %q, want %d and %q", name, got.code, got.stdout+got.stderr, k.want, k.word)
		}

		if argv := fileText(t, filepath.Join(c.front, "argv")); strings.Contains(argv, token) {
			t.Errorf("%s: the token reached the engine's arguments: %q", name, argv)
		}

		if held := fileText(t, filepath.Join(c.front, "env-token")); held != token {
			t.Errorf("%s: the engine's environment held %q, want the token by name", name, held)
		}
	}
}

// create_token discards a new token only when the API refused it; a check that could not run keeps
// it, saying why; and a read at the end of the input ends the loop.
func TestCreateTokenDiscardsOnlyARefusedToken(t *testing.T) {
	t.Parallel()

	c := newCheckWorld(t)
	token := fixtureToken()
	unreachable := fakeAnswer{"", "curl: (6) Could not resolve host: api.anthropic.com", "6"}
	noEngine := fakeAnswer{"", "Error: cannot connect to Podman", "125"}
	refused := fakeAnswer{"401", "", "0"}

	for name, k := range map[string]struct {
		setup, stdin string
		e            fakeAnswer
		want         int
		saved        bool
		word         string
	}{
		"setup-token's token, accepted":      {token, "", fakeAnswer{"200", "", "0"}, 0, true, "Token created successfully"},
		"setup-token's token, refused":       {token, "", refused, 1, false, "the API refused it"},
		"setup-token's token, check not run": {token, "", unreachable, 0, true, "Could not resolve host"},
		"and says it was not checked":        {token, "", noEngine, 0, true, "could not be checked"},
		"a pasted token, check not run":      {"no token here", "\n" + token, noEngine, 0, true, "cannot connect"},
		"a pasted token, refused, then n":    {"no token here", "\n" + token + "\nn\n", refused, 1, false, "the API refused it"},
		"a pasted token, refused, then the input closes": {
			"no token here", "\n" + token + "\n", refused,
			1, false, "the API refused it",
		},
		"no token pasted before the input closes": {"no token here", "\n", fakeAnswer{"200", "", "0"}, 1, false, "the input closed"},
	} {
		dir := filepath.Join(c.root, "create-"+strings.NewReplacer(" ", "-", ",", "", "'", "").Replace(name))
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}

		// container_cmd stands for the setup-token run, printing what it would; the pids limit is
		// settled first, as the launcher settles it before any token is made.
		got := c.run(`ccy_container_limits
container_cmd() { printf '%s\n' "$SETUP_OUT"; }
create_token "$1" placeholder-gh claude-yolo:latest ccy work
`, k.stdin, append(c.env(k.e), "SETUP_OUT="+k.setup), dir)

		saved := false

		files, err := filepath.Glob(filepath.Join(dir, "work.*.token"))
		if err != nil {
			t.Fatal(err)
		}

		if len(files) == 1 {
			saved = strings.TrimSpace(fileText(t, files[0])) == token
		}

		if got.code != k.want || saved != k.saved || !strings.Contains(got.stdout+got.stderr, k.word) {
			t.Errorf("%s: exit %d saved %v, want %d and %v, and the word %q\n%s%s",
				name, got.code, saved, k.want, k.saved, k.word, got.stdout, got.stderr)
		}
	}
}
