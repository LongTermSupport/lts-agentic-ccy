package ccylaunch

// Ports the library half of scripts/test-ccy-lifecycle.bash of fedora-desktop: the host side of
// --max-age, --run-for and --until, which decide when a session is restarted or told to stop.
// A value read wrongly (a typo taken as "off", a deadline that restarts at every relaunch) costs
// a session, so every refusal here is a way the options could be silently wrong. The libraries are
// the ones in this repository; the plugin is tested in ccylifecycle_test.go.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// lifecyclePrelude gives every script a clean slate (nothing inherited from the shell running the
// test) and the case's helpers.
const lifecyclePrelude = `unset "${!PINGBUS_@}" "${!AGENT_BUS_@}" CCY_SESSION_NAME
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
SCRIPT_DIR="$FRONT"
cd "$PROJECT" || exit 99
reset_env() {
    unset CCY_MAX_AGE CCY_RESTART_WARN_MINUTES CCY_RELAUNCH_DEADLINE_EPOCH
    unset CCY_LIFECYCLE_MAX_AGE_SECONDS CCY_LIFECYCLE_DEADLINE_EPOCH CCY_LIFECYCLE_WARN_MINUTES
    unset CCY_LIFECYCLE_RUN_FOR_SECONDS CCY_LIFECYCLE_UNTIL_TEXT CCY_LIFECYCLE_LAUNCH_ID
    unset CCY_CLAUDE_WRAPPER
}
reset_env
# validate <max-age> <run-for> <until> [no-supervise] — the outcome as one line.
validate() {
    local rc
    ccy_lifecycle_validate_options "$1" "$2" "$3" "${4:-false}"
    rc=$?
    printf 'rc=%s age=%s run=%s until=%s dl=%s warn=%s' "$rc" "${CCY_LIFECYCLE_MAX_AGE_SECONDS:-}" \
        "${CCY_LIFECYCLE_RUN_FOR_SECONDS:-}" "${CCY_LIFECYCLE_UNTIL_TEXT:-}" \
        "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}" "${CCY_LIFECYCLE_WARN_MINUTES:-}"
}
`

type lifeWorld struct {
	t       *testing.T
	root    string
	project string
	front   string
}

func newLifeWorld(t *testing.T) *lifeWorld {
	t.Helper()

	root := t.TempDir()
	w := &lifeWorld{t: t, root: root, project: filepath.Join(root, "project"), front: filepath.Join(root, "front")}

	if err := os.MkdirAll(filepath.Join(w.project, ".claude", "ccy"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(w.front, 0o750); err != nil {
		t.Fatal(err)
	}

	// The launcher validates from the project directory, where it looks for a supervisor that
	// takes --plugin; every case runs in a stand-in project whose supervisor declares the API.
	w.supervisor("_PLUGIN_API_MAJOR = 1\n")

	// The library reads the supervisor only through the Go front beside the launcher.
	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	return w
}

func (w *lifeWorld) supervisorPath() string {
	return filepath.Join(w.project, ".claude", "ccy", "claude-supervise.py")
}

func (w *lifeWorld) supervisor(text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(w.supervisorPath(), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *lifeWorld) noSupervisor() {
	w.t.Helper()

	if err := os.Remove(w.supervisorPath()); err != nil {
		w.t.Fatal(err)
	}
}

// run is a script with the three libraries sourced, after the prelude.
func (w *lifeWorld) run(script string, args ...string) bashResult {
	w.t.Helper()

	return runLibIn(w.t, w.project, []string{"FRONT=" + w.front, "PROJECT=" + w.project},
		[]string{"session-registry", "restart-request", "session-lifecycle"}, lifecyclePrelude+script, args...)
}

func (w *lifeWorld) validate(maxAge, runFor, until string, noSupervise ...string) bashResult {
	w.t.Helper()

	return w.run(`validate "$@"`, append([]string{maxAge, runFor, until}, noSupervise...)...)
}

func TestDurationsAreReadStrictly(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	for in, want := range map[string]string{
		"90m": "5400", "12h": "43200", "3d": "259200", "1d12h": "129600", "1h30m": "5400", "2d3h4m": "183840",
		"08h": "28800", // leading zeros are decimal, not octal
	} {
		if got := w.run(`ccy_lifecycle_parse_duration "$1" test`, in); got.code != 0 || strings.TrimSpace(got.stdout) != want {
			t.Errorf("%s: want %s, got %q (status %d)", in, want, got.stdout, got.code)
		}
	}

	for _, bad := range []string{"", "abc", "3 days", "1h1d", "5", "-5m", "1.5h", "12H", "3d!", "99999d", "1h30", " 3d", "3d "} {
		got := w.run(`ccy_lifecycle_parse_duration "$1" --max-age`, bad)
		if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "90m, 12h, 3d or 1d12h") {
			t.Errorf("%q must be refused with the accepted forms: status %d stdout %q stderr %q", bad, got.code, got.stdout, got.stderr)
		}
	}

	for in, want := range map[string]string{"5400": "1h30m", "129600": "1d12h", "60": "1m", "2592000": "30d", "0": "0m"} {
		if got := strings.TrimSpace(w.run(`ccy_lifecycle_describe "$1"`, in).stdout); got != want {
			t.Errorf("describe %ss: want %s, got %q", in, want, got)
		}
	}
}

func TestAnUntilTimeIsTheNextTimeItIsThatOnTheClock(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)
	now := time.Date(2026, time.October, 3, 12, 0, 0, 0, time.UTC)
	at := func(day int, hour, minute int) string {
		return fmt.Sprint(time.Date(2026, time.October, day, hour, minute, 0, 0, time.UTC).Unix())
	}

	for in, want := range map[string]string{
		"17:30": at(3, 17, 30), // later today
		"09:05": at(4, 9, 5),   // has passed, so tomorrow
		"12:00": at(4, 12, 0),  // not in the future, so tomorrow
		"12:01": at(3, 12, 1),
		"00:00": at(4, 0, 0),
		"23:59": at(3, 23, 59),
	} {
		got := w.run(`TZ=UTC ccy_lifecycle_parse_until "$1" "$2"`, in, fmt.Sprint(now.Unix()))
		if got.code != 0 || strings.TrimSpace(got.stdout) != want {
			t.Errorf("--until %s: want %s, got %q (status %d) %s", in, want, got.stdout, got.code, got.stderr)
		}
	}

	for _, bad := range []string{"", "25:00", "24:00", "9:05", "17:60", "1730", "17:5", "17:30:00", "17.30", "noon", " 17:30"} {
		got := w.run(`TZ=UTC ccy_lifecycle_parse_until "$1" "$2"`, bad, fmt.Sprint(now.Unix()))
		if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "HH:MM") {
			t.Errorf("--until %q must be refused with HH:MM: status %d stdout %q stderr %q", bad, got.code, got.stdout, got.stderr)
		}
	}
}

func TestTheOptionsAreValidatedAsAWhole(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	for _, c := range []struct {
		label                  string
		maxAge, runFor, until  string
		noSupervise, want, err string
	}{
		{"nothing given: every feature is off", "", "", "", "", "rc=0 age= run= until= dl= warn=", ""},
		{"--max-age 3d", "3d", "", "", "", "rc=0 age=259200 run= until= dl= warn=", ""},
		{"--max-age at the 30m floor", "30m", "", "", "", "rc=0 age=1800 run= until= dl= warn=", ""},
		{"--max-age at the 30d ceiling", "30d", "", "", "", "rc=0 age=2592000 run= until= dl= warn=", ""},
		{"--max-age below the floor is refused", "29m", "", "", "", "rc=1 age= run= until= dl= warn=", "between 30m and 30d"},
		{"--max-age above the ceiling is refused", "31d", "", "", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--max-age 0m is refused", "0m", "", "", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--max-age garbage is refused", "soon", "", "", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--run-for 2h", "", "2h", "", "", "rc=0 age= run=7200 until= dl= warn=", ""},
		{"--run-for 1m is the floor", "", "1m", "", "", "rc=0 age= run=60 until= dl= warn=", ""},
		{"--run-for 0m is refused", "", "0m", "", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--run-for garbage is refused", "", "later", "", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--until 17:30", "", "", "17:30", "", "rc=0 age= run= until=17:30 dl= warn=", ""},
		{"--until garbage is refused", "", "", "5pm", "", "rc=1 age= run= until= dl= warn=", ""},
		{"--run-for with --until is refused", "", "2h", "17:30", "", "rc=1 age= run= until= dl= warn=", "use one"},
		{"--max-age with --run-for is allowed", "3d", "2h", "", "", "rc=0 age=259200 run=7200 until= dl= warn=", ""},
		{"a feature with --no-supervise is refused", "3d", "", "", "true", "rc=1 age=259200 run= until= dl= warn=", "no-supervise"},
		{"no feature with --no-supervise is fine", "", "", "", "true", "rc=0 age= run= until= dl= warn=", ""},
	} {
		args := []string{}
		if c.noSupervise != "" {
			args = append(args, c.noSupervise)
		}

		got := w.validate(c.maxAge, c.runFor, c.until, args...)
		if got.stdout != c.want || !strings.Contains(got.stderr, c.err) {
			t.Errorf("%s: want %q (stderr with %q), got %q (stderr %q)", c.label, c.want, c.err, got.stdout, got.stderr)
		}
	}
}

func TestTheProjectsSupervisorMustTakeThePluginBeforeAnyPrompt(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	status := func(maxAge, until string) bashResult { return w.validate(maxAge, "", until) }

	w.noSupervisor()

	if got := status("3d", ""); !strings.HasPrefix(got.stdout, "rc=1") || !strings.Contains(got.stderr, "no hooks-daemon supervisor") {
		t.Errorf("no supervisor: a feature is refused, saying the project has none: %q %q", got.stdout, got.stderr)
	}

	if got := status("", ""); !strings.HasPrefix(got.stdout, "rc=0") {
		t.Errorf("no supervisor: no feature is still fine: %q", got.stdout)
	}

	w.supervisor("import argparse\n")

	if got := status("", "17:30"); !strings.HasPrefix(got.stdout, "rc=1") || !strings.Contains(got.stderr, "predates the plugin API") {
		t.Errorf("a supervisor without the plugin API: --until is refused, saying to upgrade: %q %q", got.stdout, got.stderr)
	}

	w.supervisor("_PLUGIN_API_MAJOR = 2\n")

	if got := status("3d", ""); !strings.HasPrefix(got.stdout, "rc=1") || !strings.Contains(got.stderr, "API 2") {
		t.Errorf("a supervisor on another plugin API major is refused, naming both majors: %q %q", got.stdout, got.stderr)
	}

	// A wrapper the host sets is left to the entrypoint to judge.
	got := w.run(`CCY_CLAUDE_WRAPPER='python3 /elsewhere/claude-supervise.py --' validate 3d "" ""`)
	if !strings.HasPrefix(got.stdout, "rc=0") {
		t.Errorf("a host CCY_CLAUDE_WRAPPER is left to the entrypoint to judge: %q %q", got.stdout, got.stderr)
	}
}

func TestHostDefaultsReachThePluginAndArgumentsBeatThem(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	for _, c := range []struct{ label, script, want string }{
		{"CCY_MAX_AGE is the default for --max-age", `CCY_MAX_AGE=2d; ccy_lifecycle_validate_options "" "" "" false; printf 'age=%s' "$CCY_LIFECYCLE_MAX_AGE_SECONDS"`, "age=172800"},
		{"--max-age beats CCY_MAX_AGE", `CCY_MAX_AGE=2d; ccy_lifecycle_validate_options 6h "" "" false; printf 'age=%s' "$CCY_LIFECYCLE_MAX_AGE_SECONDS"`, "age=21600"},
		{"CCY_RESTART_WARN_MINUTES reaches the plugin", `CCY_RESTART_WARN_MINUTES=25; ccy_lifecycle_validate_options 3d "" "" false; printf 'warn=%s' "$CCY_LIFECYCLE_WARN_MINUTES"`, "warn=25"},
		{"…and is ignored when there is no maximum age", `CCY_RESTART_WARN_MINUTES=25; ccy_lifecycle_validate_options "" "" "" false; printf 'rc=%s warn=%s' "$?" "${CCY_LIFECYCLE_WARN_MINUTES:-}"`, "rc=0 warn="},
		{"an empty CCY_RESTART_WARN_MINUTES means the default", `CCY_RESTART_WARN_MINUTES=""; ccy_lifecycle_validate_options 3d "" "" false; printf 'rc=%s' "$?"`, "rc=0"},
	} {
		if got := w.run(c.script); got.stdout != c.want {
			t.Errorf("%s: want %q, got %q %s", c.label, c.want, got.stdout, got.stderr)
		}
	}

	got := w.run(`CCY_MAX_AGE=forever; ccy_lifecycle_validate_options "" "" "" false; echo "rc=$?"`)
	if !strings.Contains(got.stdout, "rc=1") || !strings.Contains(got.stderr, "CCY_MAX_AGE") {
		t.Errorf("a bad CCY_MAX_AGE is refused, naming the variable and not the option: %q %q", got.stdout, got.stderr)
	}

	for _, bad := range []string{"0", "241", "abc", "-3", "1000"} {
		if got := w.run(`CCY_RESTART_WARN_MINUTES="$1"; ccy_lifecycle_validate_options 3d "" "" false; echo "rc=$?"`, bad); !strings.Contains(got.stdout, "rc=1") {
			t.Errorf("CCY_RESTART_WARN_MINUTES=%q is refused: %q", bad, got.stdout)
		}
	}

	got = w.run(`CCY_RESTART_WARN_MINUTES=30; ccy_lifecycle_validate_options 30m "" "" false; echo "rc=$?"`)
	if !strings.Contains(got.stdout, "rc=1") || !strings.Contains(got.stderr, "shorter than the maximum age") {
		t.Errorf("a warning as long as the maximum age is refused, saying so: %q %q", got.stdout, got.stderr)
	}
}

func TestARelaunchKeepsTheDeadline(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	got := w.run(`CCY_RELAUNCH_DEADLINE_EPOCH=1790007200; ccy_lifecycle_validate_options 3d "" "" false
printf 'dl=%s left=%s' "$CCY_LIFECYCLE_DEADLINE_EPOCH" "${CCY_RELAUNCH_DEADLINE_EPOCH:-gone}"`)
	if got.stdout != "dl=1790007200 left=gone" {
		t.Errorf("the carried deadline is taken, and consumed: %q %s", got.stdout, got.stderr)
	}

	got = w.run(`CCY_RELAUNCH_DEADLINE_EPOCH=1790007200; ccy_lifecycle_validate_options "" 3h "" false
printf 'dl=%s run=%s' "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}" "$CCY_LIFECYCLE_RUN_FOR_SECONDS"`)
	if got.stdout != "dl= run=10800" {
		t.Errorf("an explicit --run-for beats the carried deadline: %q %s", got.stdout, got.stderr)
	}

	got = w.run(`CCY_RELAUNCH_DEADLINE_EPOCH=tomorrow; ccy_lifecycle_validate_options 3d "" "" false; echo "rc=$?"`)
	if !strings.Contains(got.stdout, "rc=1") {
		t.Errorf("a carried deadline that is not an epoch is refused: %q %s", got.stdout, got.stderr)
	}
}

func TestTheDeadlineIsFixedWhenTheContainerIsAboutToStart(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)

	got := w.run(`ccy_lifecycle_validate_options 3d 2h "" false
ccy_lifecycle_finalize 1790000000 2>"$PROJECT/final.err"
printf 'dl=%s\n' "$CCY_LIFECYCLE_DEADLINE_EPOCH"
first="$CCY_LIFECYCLE_LAUNCH_ID"
ccy_lifecycle_finalize 1790000001 2>/dev/null
[ "$first" != "$CCY_LIFECYCLE_LAUNCH_ID" ] && echo different || echo same
[[ "$CCY_LIFECYCLE_LAUNCH_ID" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{7,63}$ ]] && echo shape-ok || echo shape-bad
cat "$PROJECT/final.err"`)

	lines := strings.Split(got.stdout, "\n")
	if len(lines) < 4 || lines[0] != "dl=1790007200" || lines[1] != "different" || lines[2] != "shape-ok" {
		t.Errorf("--run-for is added to the launch time; each launch gets its own id, in a shape the plugin accepts: %q %s", got.stdout, got.stderr)
	}

	if !strings.Contains(got.stdout, "Session limits: restart after 3d; deadline at ") {
		t.Errorf("it says what is in force: %q", got.stdout)
	}

	now := fmt.Sprint(time.Date(2026, time.October, 3, 12, 0, 0, 0, time.UTC).Unix())
	until := fmt.Sprint(time.Date(2026, time.October, 4, 9, 5, 0, 0, time.UTC).Unix())

	got = w.run(`ccy_lifecycle_validate_options "" "" 09:05 false
TZ=UTC ccy_lifecycle_finalize "$1" 2>/dev/null
printf 'dl=%s' "$CCY_LIFECYCLE_DEADLINE_EPOCH"`, now)
	if got.stdout != "dl="+until {
		t.Errorf("--until is resolved at launch: want dl=%s, got %q", until, got.stdout)
	}

	got = w.run(`ccy_lifecycle_validate_options "" "" "" false
ccy_lifecycle_finalize 1790000000 2>"$PROJECT/quiet.err"
printf 'dl=%s quiet=%s' "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}" "$(cat "$PROJECT/quiet.err")"`)
	if got.stdout != "dl= quiet=" {
		t.Errorf("no option: nothing is announced and no deadline is set: %q", got.stdout)
	}
}

func TestTheRegistryClassifiesTheLifecycleFlags(t *testing.T) {
	t.Parallel()

	w := newLifeWorld(t)
	sid := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"

	for flag, want := range map[string]string{"--max-age": "keep-value", "--run-for": "drop-value", "--until": "drop-value"} {
		if got := strings.TrimSpace(w.run(`ccy_registry_flag_class "$1"`, flag).stdout); got != want {
			t.Errorf("%s: want %s, got %q", flag, want, got)
		}
	}

	// --token is a launch choice: the handler passes the token the session actually used, so the
	// walk removes the typed one.
	for _, c := range []struct {
		label string
		args  []string
		want  string
	}{
		{"a relaunch keeps --max-age and drops --run-for", []string{"--token", "work", "--max-age", "3d", "--run-for", "2h", "-c"}, "--max-age|3d|--resume|" + sid},
		{"…--until too", []string{"--until", "17:30", "--max-age", "3d"}, "--max-age|3d|--resume|" + sid},
		{"the value of --run-for is not mistaken for an opening message", []string{"--run-for", "2h"}, "--resume|" + sid},
	} {
		got := w.run(`ccy_restart_relaunch_args "$@" | tr '\0' '|' | awk '{sub(/\|$/, ""); print}'`, append([]string{sid}, c.args...)...)
		if strings.TrimSpace(got.stdout) != c.want {
			t.Errorf("%s: want %q, got %q %s", c.label, c.want, got.stdout, got.stderr)
		}
	}
}

func TestTheLauncherAndImageWireTheLifecycleLibraryIn(t *testing.T) {
	t.Parallel()

	dir := launcherDir(t)
	launcher := fileText(t, filepath.Join(dir, "claude-yolo"))
	dockerfile := fileText(t, filepath.Join(dir, "Dockerfile"))
	plugin := fileText(t, filepath.Join(dir, "supervisor-plugins", "ccy_lifecycle.py"))
	entrypoint := fileText(t, filepath.Join(dir, "entrypoint.sh"))
	restart := fileText(t, filepath.Join(dir, "lib", "restart-request.bash"))

	count := func(text string, re string) int { return len(regexp.MustCompile(re).FindAllString(text, -1)) }
	code := func(text string) string { return regexp.MustCompile(`(?m)^[ \t]*#.*\n`).ReplaceAllString(text, "") }

	one := func(label, text, re string) {
		t.Helper()

		if n := count(text, re); n != 1 {
			t.Errorf("%s: %d matches of %q, want 1", label, n, re)
		}
	}

	one("the launcher sources the library", launcher, regexp.QuoteMeta(`source "$SCRIPT_DIR/lib/session-lifecycle.bash"`))
	one("the launcher lists the library in CCY_LIBS", launcher, `(?m)^CCY_LIBS=\(.* session-lifecycle( |\))`)

	for _, flag := range []string{"--max-age", "--run-for", "--until"} {
		one("the launcher parses "+flag, launcher, regexp.QuoteMeta(`elif [ "$arg" = "`+flag+`" ]; then`))
		one("the launcher help documents "+flag, launcher, `(?m)^  `+flag+` `)
	}

	one("the unknown-flag suggestion list knows the new flags", launcher, `(?m)^\s+--max-age --run-for --until$`)

	for _, v := range []string{"CCY_LIFECYCLE_LAUNCH_ID", "CCY_LIFECYCLE_MAX_AGE_SECONDS", "CCY_LIFECYCLE_DEADLINE_EPOCH", "CCY_LIFECYCLE_WARN_MINUTES"} {
		one("the launcher passes "+v+" into the container", launcher, regexp.QuoteMeta(`-e "`+v+`=`))
	}

	one("the launcher validates the options after parsing", launcher,
		regexp.QuoteMeta(`ccy_lifecycle_validate_options "$OPT_MAX_AGE" "$OPT_RUN_FOR" "$OPT_UNTIL" "$NO_SUPERVISE_MODE" || exit 1`))
	one("the launcher resolves the deadline just before the container starts", launcher, regexp.QuoteMeta(`ccy_lifecycle_finalize || exit 1`))

	label := regexp.MustCompile(`(?m)^LABEL claude-yolo-version="([0-9]+\.[0-9]+)`).FindStringSubmatch(dockerfile)
	required := regexp.MustCompile(`(?m)^REQUIRED_CONTAINER_VERSION="([0-9]+\.[0-9]+)`).FindStringSubmatch(launcher)

	if label == nil || required == nil || label[1] != required[1] {
		t.Errorf("the Dockerfile label %v and REQUIRED_CONTAINER_VERSION %v must agree", label, required)
	}

	one("the Dockerfile ships the plugin directory", dockerfile, regexp.QuoteMeta(`COPY supervisor-plugins/ /opt/claude-yolo/supervisor-plugins/`))

	if n := count(dockerfile, `chown -R root:root /opt/claude-yolo/supervisor-plugins|chmod 755 /opt/claude-yolo/supervisor-plugins|chmod 644 /opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py`); n != 3 {
		t.Errorf("the plugin directory is root owned, directory 755, file 644: %d of 3 lines", n)
	}

	api := regexp.MustCompile(`(?m)^PLUGIN_API = ([0-9]+)$`).FindStringSubmatch(plugin)
	if api == nil {
		t.Fatal("the plugin declares no PLUGIN_API")
	}

	if got := strings.TrimSpace(runLibIn(t, t.TempDir(), nil, []string{"session-lifecycle"}, `printf '%s' "$CCY_LIFECYCLE_PLUGIN_API_MAJOR"`).stdout); got != api[1] {
		t.Errorf("the host probes for the plugin API major %q, the plugin declares %q", got, api[1])
	}

	if !strings.Contains(entrypoint, `exec /usr/local/bin/_ccy-start-claude "$@"`) {
		t.Error("the entrypoint does not hand the session's command to ccy-start-claude")
	}

	if !strings.Contains(entrypoint, `export CCY_CLAUDE_WRAPPER CCY_SUPERVISOR_PATH CCY_NO_SUPERVISOR CCY_LIFECYCLE_MAX_AGE_SECONDS CCY_LIFECYCLE_DEADLINE_EPOCH`) {
		t.Error("the entrypoint does not export the lifecycle settings a project's ccy.env may set")
	}

	if n := strings.Count(code(launcher), "restarted.json"); n != 0 {
		t.Errorf("outside comments the launcher never touches restarted.json: %d mentions", n)
	}

	if n := strings.Count(code(restart), "restarted.json"); n != 0 {
		t.Errorf("the library never touches restarted.json either: %d mentions", n)
	}
}

func TestARestartCarriesTheDeadlineAndLeavesTheNextSupervisorsMarker(t *testing.T) {
	t.Parallel()

	w := newHandlerWorld(t)
	good := goodRequest(t)

	deadline := func(name string) string {
		t.Helper()

		return strings.TrimSpace(fileText(t, w.path(name+".argv", ".deadline")))
	}

	marker := func(name string) bool {
		_, err := os.Lstat(filepath.Join(w.path("proj-"+name, ""), ".claude", "ccy", "state", "restarted.json"))

		return err == nil
	}

	got := w.run(handlerCase{name: "carry", body: good, update: "0", args: []string{"--max-age", "3d", "--run-for", "2h"}}, "CCY_LIFECYCLE_DEADLINE_EPOCH=1790007200")
	wantResult(t, "a restart consumes the request", got, "rc=0 update=1 exec=true request=gone")

	if !marker("carry") {
		t.Error("a restart leaves restarted.json for the next supervisor")
	}

	if want := "--token|" + w.token + "|--no-ssh|--max-age|3d|--resume|" + restartSID; w.argv("carry") != want {
		t.Errorf("the relaunch drops --run-for: %q, want %q", w.argv("carry"), want)
	}

	if deadline("carry") != "deadline=1790007200" {
		t.Errorf("the relaunch carries the deadline: %q", deadline("carry"))
	}

	w.run(handlerCase{name: "nodeadline", body: good, update: "0", args: []string{"--max-age", "3d"}})

	if deadline("nodeadline") != "deadline=unset" {
		t.Errorf("without a deadline nothing is carried: %q", deadline("nodeadline"))
	}
}
