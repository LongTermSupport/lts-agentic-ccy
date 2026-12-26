package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports scripts/test-ccy-token-handoff.bash, third batch: the launcher's terminal-insulation entry
// point, read from the launcher and run on a terminal from script(1), with a fake tmux that logs
// what it was given and runs the pane's command. No failure message prints the token: every text
// that could hold it goes through clean.

// paneTmux logs each call's argv and what of the launch's variables is in its environment: a server
// it started would keep them for every pane. new-session notes the modes of the hand-off file named
// on the pane's command, then runs that command as a server already running would, without this
// client's CCY_TEAMS_HOST_VARS.
const paneTmux = `#!/usr/bin/env bash
{ printf 'ARGV'; printf ' %q' "$@"; printf '\n'
  printf 'ENV GH_TOKEN=%s HANDOFF=%s\n' "${GH_TOKEN-unset}" "${CCY_GH_TOKEN_HANDOFF-unset}"
  printf 'TMUXFRONT %s\n' "${CCY_LAUNCHER_FRONT-unset}"
  sub="$1"; [ "$sub" = -L ] && sub="$3"
  printf 'TMUXPIDS %s %s\n' "$sub" "${CCY_PIDS_LIMIT-unset}"; } >>"$T_LOG"
[ "$1" = -L ] && shift 2
case "$1" in
list-sessions) [ -f "$T_SESSIONS" ] && cat "$T_SESSIONS"; exit 0 ;;
list-clients) echo "can't find session: $3" >&2; exit 1 ;;
new-session)
    while [ "$#" -gt 0 ] && [ "$1" != -- ]; do shift; done
    shift
    pane=()
    while [ "$#" -gt 0 ] && [ "$1" != ';' ]; do pane+=("$1"); shift; done
    for a in "${pane[@]}"; do
        case "$a" in CCY_GH_TOKEN_HANDOFF=*)
            f="${a#*=}"
            printf 'MODES file=%s dir=%s\n' "$(stat -c %a "$f")" "$(stat -c %a "$(dirname "$f")")" >>"$T_LOG" ;;
        esac
    done
    env -u CCY_TEAMS_HOST_VARS "${pane[@]}" </dev/null >>"$T_LOG" 2>&1
    exit 0 ;;
attach-session) [ -f "$T_SESSIONS" ] && exit 1; exit 0 ;;
esac
exit 0
`

const paneSystemdRun = `#!/usr/bin/env bash
{ printf 'ARGV systemd-run'; printf ' %q' "$@"; printf '\n'; } >>"$T_LOG"
while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
shift
exec "$@"
`

// paneCcyTeams answers the session name only: T_TAKEOVER is its answer for a launch that takes
// over a stopped record.
const paneCcyTeams = `#!/usr/bin/env bash
printf 'NAMEDIR %s\n' "$6" >>"$T_LOG"
if [ -n "${T_TAKEOVER:-}" ]; then printf '%s\n' "$T_TAKEOVER"; else printf '%s-%s\n' "$3" "$4"; fi
`

const paneSystemdEscape = `#!/usr/bin/env bash
printf '%s\n' "${!#}"
`

// paneFzf is Esc, or the first row offered.
const paneFzf = `#!/usr/bin/env bash
IFS= read -r first
while IFS= read -r _; do :; done
[ "$T_FZF" = esc ] && exit 130
printf '%s\n' "$first"
`

const paneLoadLibs = `#!/usr/bin/env bash
for lib in $T_LIBS; do
    source "$T_LIB/$lib.bash" || { echo "LOAD failed at $lib"; exit 1; }
done
`

// paneInner is the launcher re-run inside the session: it prints what it holds.
const paneInner = `#!/usr/bin/env bash
export -n GH_TOKEN CLAUDE_CODE_OAUTH_TOKEN CLAUDE_OAUTH_TOKEN
for lib in $T_LIBS; do
    source "$T_LIB/$lib.bash" || { echo "LOAD failed at $lib"; exit 1; }
done
printf 'INNER GH_TOKEN=%s HANDOFF=%s CHILD=%s\n' "${GH_TOKEN-unset}" "${CCY_GH_TOKEN_HANDOFF-unset}" \
    "$(bash -c 'printf %s "${GH_TOKEN-unset}/${CCY_GH_TOKEN_HANDOFF-unset}"')"
printf 'PANEPIDS %s\n' "${CCY_PIDS_LIMIT-unset}"
printf 'HOSTVARS %s\n' "${CCY_TEAMS_HOST_VARS-unset}"
rc=0
record="$(grep -h -E '^(name|fresh-if-no-conversation)=' "$CCY_STATE_DIR"/sessions/*)" || rc=$?
case "$rc" in
0 | 1) ;;
*) record="UNREADABLE(grep exit $rc)" ;;
esac
printf 'RECORD %s\n' "$(tr '\n' ' ' <<<"$record")"
`

// paneDriver is the outer launcher: the caller's token and the settled pids limit held as plain
// variables, then the launcher's own entry point.
const paneDriver = paneLoadLibs + `GH_TOKEN="$T_CALLER_TOKEN"
[ -z "${T_PIDS_LIMIT:-}" ] || CCY_PIDS_LIMIT="$T_PIDS_LIMIT"
[ -z "${T_PIDS_EXPORT:-}" ] || export CCY_PIDS_LIMIT
"$T_ENTRY" proj "$T_INNER" --no-ssh
rc=$?
printf 'RETURNED rc=%s GH_TOKEN=%s\n' "$rc" "${GH_TOKEN-unset}" >>"$T_LOG"
exit "$rc"
`

const (
	paneInnerBare = "INNER GH_TOKEN=unset HANDOFF=unset CHILD=unset/unset"
	paneOnTTY     = `bash "$T_DRIVER"`
	paneEntryMark = ` "$PROJECT_NAME" "$CCY_LAUNCHER_PATH" "$@" || exit 1`
)

type paneWorld struct {
	*handoffWorld

	bin, log, sessions, state, inner, driver, entry string
}

func newPaneWorld(t *testing.T) *paneWorld {
	t.Helper()

	if _, err := exec.LookPath("script"); err != nil {
		t.Fatalf("script is not installed; the launcher insulates only on a terminal: %v", err)
	}

	base := newHandoffWorld(t)
	w := &paneWorld{
		handoffWorld: base,
		bin:          filepath.Join(base.scratch, "bin"),
		log:          filepath.Join(base.scratch, "log"),
		sessions:     filepath.Join(base.scratch, "tmux-sessions"),
		state:        filepath.Join(base.scratch, "state"),
		inner:        filepath.Join(base.scratch, "inner-launcher"),
		driver:       filepath.Join(base.scratch, "driver.bash"),
	}

	// Read so the Go test cache sees what only a bash child sources.
	for _, name := range []string{"common-pure", "session-registry", "tmux-session", "launcher-path"} {
		fileText(t, filepath.Join(base.lib, "lib", name+".bash"))
	}

	entries := launcherLines(fileText(t, filepath.Join(base.lib, "claude-yolo")), func(line string) bool {
		return strings.Contains(line, paneEntryMark)
	})
	if len(entries) != 1 {
		t.Fatalf("want one terminal-insulation entry point, got %q", entries)
	}

	w.entry = strings.Fields(entries[0])[0]

	if err := os.MkdirAll(w.bin, 0o700); err != nil {
		t.Fatal(err)
	}

	for path, text := range map[string]string{
		filepath.Join(w.bin, "tmux"):           paneTmux,
		filepath.Join(w.bin, "systemd-run"):    paneSystemdRun,
		filepath.Join(w.bin, "systemd-escape"): paneSystemdEscape,
		filepath.Join(w.bin, "ccy-teams"):      paneCcyTeams,
		filepath.Join(w.bin, "fzf"):            paneFzf,
		w.inner:                                paneInner,
		w.driver:                               paneDriver,
	} {
		w.executable(path, text)
	}

	return w
}

func (w *paneWorld) executable(path, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(path, []byte(text), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

// clean is text safe to print in a failure.
func (w *paneWorld) clean(text string) string {
	return strings.ReplaceAll(text, w.token, "<TOKEN>")
}

func (w *paneWorld) paneEnv(extra ...string) []string {
	var env []string

	for _, pair := range w.environ() {
		if !strings.HasPrefix(pair, "CCY_") && !strings.HasPrefix(pair, "TMUX") && !strings.HasPrefix(pair, "T_") {
			env = append(env, pair)
		}
	}

	env = append(env,
		"PATH="+w.bin+":"+os.Getenv("PATH"), "HOME="+w.scratch, "SHELL=/bin/bash",
		"XDG_RUNTIME_DIR="+w.runtime, "CCY_STATE_DIR="+w.state,
		"T_LOG="+w.log, "T_SESSIONS="+w.sessions, "T_FZF=esc", "T_LIB="+filepath.Join(w.lib, "lib"),
		"T_LIBS=token-handoff common-pure session-registry tmux-session",
		"T_INNER="+w.inner, "T_DRIVER="+w.driver, "T_ENTRY="+w.entry)

	return append(env, extra...)
}

// run empties the log, runs the command in the project and returns its output without carriage
// returns, and its exit status.
func (w *paneWorld) run(env []string, name string, args ...string) (string, int) {
	w.t.Helper()

	if err := rootfs.WriteFile(w.log, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = w.project
	cmd.Env = env

	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("%s did not run: %v", name, err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the launch did not end in time:\n%s", w.clean(out.String()))
		}

		code = exit.ExitCode()
	}

	return strings.ReplaceAll(out.String(), "\r", ""), code
}

// terminal runs the outer launcher on a terminal, the caller having exported token.
func (w *paneWorld) terminal(token string, extra ...string) (string, int) {
	w.t.Helper()

	return w.run(w.paneEnv(append([]string{"T_CALLER_TOKEN=" + token}, extra...)...), "script", "-qec", paneOnTTY, "/dev/null")
}

// lines are the log's lines matching pattern.
func (w *paneWorld) lines(pattern string) []string {
	w.t.Helper()

	return launcherLines(fileText(w.t, w.log), regexp.MustCompile(pattern).MatchString)
}

// wantLines checks the log's lines matching pattern are exactly want.
func (w *paneWorld) wantLines(pattern string, want ...string) {
	w.t.Helper()

	got := strings.Join(w.lines(pattern), "\n")
	if got != strings.Join(want, "\n") {
		w.t.Errorf("lines %q are %q, want %q", pattern, w.clean(got), w.clean(strings.Join(want, "\n")))
	}
}

func (w *paneWorld) wantSessions(pattern string, want int) {
	w.t.Helper()

	if got := len(w.lines(pattern)); got != want {
		w.t.Errorf("%d lines match %q, want %d; log:\n%s", got, pattern, want, w.clean(fileText(w.t, w.log)))
	}
}

func (w *paneWorld) wantRuntimeEmpty() {
	w.t.Helper()

	if left := w.leftInRuntime(); len(left) != 0 {
		w.t.Errorf("left in the runtime directory: %v", left)
	}
}

func (w *paneWorld) holding() string {
	return "INNER GH_TOKEN=" + w.token + " HANDOFF=unset CHILD=unset/unset"
}

func (w *paneWorld) detachedSession() {
	w.t.Helper()

	if err := rootfs.WriteFile(w.sessions, []byte("ccy-proj 0 "+w.project+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func TestANewSessionGivesTheInnerLauncherTheTokenAndTmuxNever(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)

	out, code := w.terminal(w.token)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^INNER `, w.holding())
	w.wantSessions(`^ARGV .* new-session `, 2) // systemd-run's and tmux's own
	w.wantSessions(`^ARGV systemd-run `, 1)

	if argv := strings.Join(w.lines(`^ARGV`), "\n"); strings.Contains(argv, w.token) {
		t.Errorf("the token is in a tmux or systemd-run argv:\n%s", w.clean(argv))
	}

	environments := w.lines(`^ENV `)
	if len(environments) == 0 {
		t.Error("no tmux call logged its environment")
	}

	for _, line := range environments {
		if line != "ENV GH_TOKEN=unset HANDOFF=unset" {
			t.Errorf("a tmux call was given %q", w.clean(line))
		}
	}

	w.wantLines(`^MODES `, "MODES file=600 dir=700")
	w.wantRuntimeEmpty()
}

func TestEscAtTheOfferRunsNothingAndRemovesTheHandoff(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	w.detachedSession()

	out, code := w.terminal(w.token)
	if code != 0 || !strings.Contains(out, "Nothing started.") {
		t.Fatalf("Esc did not quit the offer: exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^INNER `)
	w.wantSessions(`^ARGV .* new-session `, 0)
	w.wantRuntimeEmpty()
}

func TestAnAttachRefusedRunsTheLauncherHereWithTheToken(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	w.detachedSession()

	out, code := w.terminal(w.token, "T_FZF=first")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	inner := strings.Join(launcherLines(out, func(line string) bool { return strings.HasPrefix(line, "INNER ") }), "\n")
	if inner != w.holding() {
		t.Errorf("the launcher run instead holds %q: %s", w.clean(inner), w.clean(out))
	}

	w.wantSessions(`^ARGV .* new-session `, 0)
	w.wantRuntimeEmpty()
}

func TestWithNoTerminalNoSessionStartsAndTheLauncherKeepsItsToken(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)

	out, code := w.run(w.paneEnv("T_CALLER_TOKEN="+w.token), "bash", w.driver)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^RETURNED `, "RETURNED rc=0 GH_TOKEN="+w.token)
	w.wantSessions(`^ARGV`, 0)
	w.wantRuntimeEmpty()
}

func TestWithNoTokenNoHandoffFileIsNamed(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)

	out, code := w.terminal("")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^INNER `, paneInnerBare)
	w.wantLines(`^MODES `)
	w.wantRuntimeEmpty()
}

// A pane's environment is the tmux server's, so the limit travels on the pane's command.
func TestThePidsLimitReachesThePaneAndNotTmux(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, limit, export, want string
		withToken                 bool
	}{
		{name: "settled", limit: "32768", want: "32768"},
		{name: "exported", limit: "8192", export: "1", want: "8192"},
		{name: "beside a token hand-off", limit: "4096", want: "4096", withToken: true},
		{name: "none settled", want: "unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newPaneWorld(t)
			token, inner := "", paneInnerBare

			if tc.withToken {
				token, inner = w.token, w.holding()
			}

			out, code := w.terminal(token, "T_PIDS_LIMIT="+tc.limit, "T_PIDS_EXPORT="+tc.export)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, w.clean(out))
			}

			w.wantLines(`^PANEPIDS `, "PANEPIDS "+tc.want)
			w.wantLines(`^INNER `, inner)
			w.wantLines(`^TMUXPIDS new-session `, "TMUXPIDS new-session unset")

			// An export the user made is in every call's environment but the one that starts the
			// server and session, which every later session would inherit from.
			for _, line := range w.lines(`^TMUXPIDS `) {
				if tc.export == "" && !strings.HasSuffix(line, " unset") {
					t.Errorf("a tmux call has the limit in its environment: %q", line)
				}
			}
		})
	}
}

// The launch block inside the session reads the teams' descriptions from a harness's host_vars.
func TestTeamsHostVarsReachTheInnerLauncher(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	hostVars := filepath.Join(w.scratch, "harness host_vars.yml")

	out, code := w.terminal(w.token, "CCY_TEAMS_HOST_VARS="+hostVars)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^HOSTVARS `, "HOSTVARS "+hostVars)
	w.wantLines(`^INNER `, w.holding())

	out, code = w.terminal("")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	w.wantLines(`^HOSTVARS `, "HOSTVARS unset")
}

// ccy-teams answers "<name> yes" for a stopped record marked fresh-if-no-conversation: the launch's
// record is written under that name, with the mark.
func TestAStoppedRecordIsTakenOverWithItsFreshMark(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, answer, session, record string }{
		{"a new name", "", "ccy-proj", "RECORD name=ccy-proj "},
		{"a marked record", "ccy-fixed yes", "ccy-fixed", "RECORD name=ccy-fixed fresh-if-no-conversation=yes "},
		{"an unmarked record", "ccy-fixed", "ccy-fixed", "RECORD name=ccy-fixed "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newPaneWorld(t)

			out, code := w.terminal("", "T_TAKEOVER="+tc.answer)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, w.clean(out))
			}

			w.wantLines(`^NAMEDIR `, "NAMEDIR "+w.project)
			w.wantLines(`^RECORD `, tc.record)
			w.wantSessions(`^ARGV -L \S+ new-session -d -s `+tc.session+` `, 1)
		})
	}
}

// paneReport is what a program of the install says it was recorded as, and whether it was given
// the front's variable.
const paneReport = `rc=0
launcher="$(grep -h '^launcher=' "$CCY_STATE_DIR"/sessions/*)" || rc=$?
case "$rc" in
0 | 1) ;;
*) launcher="UNREADABLE(grep exit $rc)" ;;
esac
`

// install makes a claude-yolo.bash of the launcher's own SCRIPT_DIR and insulation lines, with a
// front beside it, and returns their directory.
func (w *paneWorld) install() string {
	w.t.Helper()

	launcher := fileText(w.t, filepath.Join(w.lib, "claude-yolo"))
	scriptDir := launcherLines(launcher, regexp.MustCompile(`^SCRIPT_DIR=`).MatchString)
	insulate := launcherLines(launcher, regexp.MustCompile(`^ +ccy_token_handoff_insulate `).MatchString)

	if len(scriptDir) != 1 || len(insulate) != 1 {
		w.t.Fatalf("want one SCRIPT_DIR line and one insulation line, got %q and %q", scriptDir, insulate)
	}

	dir := filepath.Join(w.scratch, "install")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}

	w.executable(filepath.Join(dir, "claude-yolo.bash"), "#!/usr/bin/env bash\n"+scriptDir[0]+
		"\nfor lib in $T_LIBS; do source \"$T_LIB/$lib.bash\" || exit 1; done\nPROJECT_NAME=proj\nset -- --no-ssh\n"+
		insulate[0]+"\n"+paneReport+"printf 'RAN %s FRONTVAR=%s\\n' \"$launcher\" \"${CCY_LAUNCHER_FRONT-unset}\"\n")
	w.executable(filepath.Join(dir, "claude-yolo"),
		paneLoadLibs+paneReport+"printf 'FRONT %s FRONTVAR=%s\\n' \"$launcher\" \"${CCY_LAUNCHER_FRONT-unset}\"\n")

	if err := rootfs.WriteFile(filepath.Join(dir, "not-executable"), []byte("#!/usr/bin/env bash\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return dir
}

func (w *paneWorld) startedAs(dir string, extra ...string) string {
	w.t.Helper()

	out, code := w.run(w.paneEnv(append(extra, "T_SCRIPT="+filepath.Join(dir, "claude-yolo.bash"))...),
		"script", "-qec", `bash "$T_SCRIPT"`, "/dev/null")
	if code != 0 {
		w.t.Fatalf("exit %d: %s", code, w.clean(out))
	}

	return out
}

// wantPane checks the session's pane runs program and no tmux call was given the front's variable.
func (w *paneWorld) wantPane(program string) {
	w.t.Helper()

	w.wantSessions(`^ARGV -L \S+ new-session .*ccy-tmux `+regexp.QuoteMeta(program)+` --no-ssh`, 1)

	given := w.lines(`^TMUXFRONT `)
	if len(given) == 0 {
		w.t.Error("no tmux call logged CCY_LAUNCHER_FRONT")
	}

	for _, line := range given {
		if line != "TMUXFRONT unset" {
			w.t.Errorf("a tmux call was given the front's variable: %q", line)
		}
	}
}

// The record and the pane name the program that started the launch: the Go front, or else every
// restore and team restart would skip it.
func TestTheRecordAndThePaneNameTheFrontThatStartedTheLaunch(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	dir := w.install()
	front := filepath.Join(dir, "claude-yolo")

	out := w.startedAs(dir, "CCY_LAUNCHER_FRONT="+front)

	w.wantLines(`^(FRONT|RAN) `, "FRONT launcher="+front+" FRONTVAR=unset")
	w.wantPane(front)

	if strings.Contains(out, "CCY_LAUNCHER_FRONT") {
		t.Errorf("the good front is warned of: %s", out)
	}
}

// Run directly, the way round a front that will not start, the bash names itself.
func TestALauncherRunDirectlyNamesItself(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	dir := w.install()
	self := filepath.Join(dir, "claude-yolo.bash")

	w.startedAs(dir)

	w.wantLines(`^(FRONT|RAN) `, "RAN launcher="+self+" FRONTVAR=unset")
	w.wantPane(self)
}

func TestAFrontThatIsNotTheSiblingIsWarnedOfAndNotUsed(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		value func(dir string) string
	}{
		{"relative", func(string) string { return "claude-yolo" }},
		{"not executable", func(dir string) string { return filepath.Join(dir, "not-executable") }},
		{"a directory", func(dir string) string { return dir }},
		{"another program", func(string) string { return "/usr/bin/env" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newPaneWorld(t)
			dir := w.install()
			self, bad := filepath.Join(dir, "claude-yolo.bash"), tc.value(dir)

			out := w.startedAs(dir, "CCY_LAUNCHER_FRONT="+bad)

			w.wantLines(`^(FRONT|RAN) `, "RAN launcher="+self+" FRONTVAR=unset")
			w.wantPane(self)

			if got := strings.Count(out, "WARNING: CCY_LAUNCHER_FRONT="+bad+" "); got != 1 {
				t.Errorf("%d warnings naming %q, want 1: %s", got, bad, out)
			}
		})
	}
}

func TestAMissingRuntimeDirectoryFailsNamingItAndStartsNoSession(t *testing.T) {
	t.Parallel()

	w := newPaneWorld(t)
	missing := filepath.Join(w.scratch, "no-such-run")

	out, code := w.terminal(w.token, "XDG_RUNTIME_DIR="+missing)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}

	if !strings.Contains(out, missing) {
		t.Errorf("the output does not say where it could not write: %s", w.clean(out))
	}

	w.wantLines(`^RETURNED rc=`, "RETURNED rc=1 GH_TOKEN="+w.token)
	w.wantSessions(`^ARGV`, 0)
}
