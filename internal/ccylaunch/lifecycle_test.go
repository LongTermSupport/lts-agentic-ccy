package ccylaunch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports scripts/test-ccy-lifecycle.bash of fedora-desktop: the host half of --max-age, --run-for and
// --until (lib/session-lifecycle.bash), the launcher's restart hand-off and how the launcher and the
// image carry the options. The options decide when a session is restarted or told to stop, so a value
// read wrongly (a typo taken as "off", a deadline that restarts at every relaunch) costs a session.

// lcPrelude gives a case the libraries it tests and the front they read the supervisor through.
// $1 is the folder holding lib/, $2 the front's folder.
const lcPrelude = `LCDIR="$1"; SCRIPT_DIR="$2"; shift 2
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
for lib in reader-status session-registry restart-request session-lifecycle; do
    source "$LCDIR/lib/$lib.bash" || exit 90
done
reset_env() {
    unset CCY_MAX_AGE CCY_RESTART_WARN_MINUTES CCY_RELAUNCH_DEADLINE_EPOCH
    unset CCY_LIFECYCLE_MAX_AGE_SECONDS CCY_LIFECYCLE_DEADLINE_EPOCH CCY_LIFECYCLE_WARN_MINUTES
    unset CCY_LIFECYCLE_RUN_FOR_SECONDS CCY_LIFECYCLE_UNTIL_TEXT CCY_LIFECYCLE_LAUNCH_ID
    unset CCY_CLAUDE_WRAPPER
}
`

// lcValidate prints how the options validator ended and what it set, as one line.
const lcValidate = `reset_env
ccy_lifecycle_validate_options "$1" "$2" "$3" "${4:-false}"
rc=$?
printf 'rc=%s age=%s run=%s until=%s dl=%s warn=%s' "$rc" "${CCY_LIFECYCLE_MAX_AGE_SECONDS:-}" \
    "${CCY_LIFECYCLE_RUN_FOR_SECONDS:-}" "${CCY_LIFECYCLE_UNTIL_TEXT:-}" \
    "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}" "${CCY_LIFECYCLE_WARN_MINUTES:-}"
`

const lcSessionID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"

// lcNow is the instant the handler is given: a request is fresh only within minutes of now, so the
// handler's clock (a date on PATH) reads this constant, and the request is stamped with it.
const lcNow = "1790000000"

// lcDroppedPrefixes are the settings a case sets for itself: run inside a ccy session, the test would
// inherit that session's agent-bus membership and lifecycle settings.
var lcDroppedPrefixes = []string{
	"PINGBUS_", "AGENT_BUS_", "CCY_LIFECYCLE_", "CCY_MAX_AGE", "CCY_RESTART_WARN_MINUTES",
	"CCY_RELAUNCH_DEADLINE_EPOCH", "CCY_CLAUDE_WRAPPER", "CCY_SESSION_NAME", "TZ=",
}

type lifecycleWorld struct {
	*handoffWorld
	front string
}

// newLifecycleWorld is the real libraries and the real Go front, in a project whose supervisor
// declares the plugin API the launcher validates against.
func newLifecycleWorld(t *testing.T) *lifecycleWorld {
	t.Helper()

	w := &lifecycleWorld{handoffWorld: newHandoffWorld(t)}
	w.front = filepath.Join(w.scratch, "front")

	if err := os.MkdirAll(w.front, 0o700); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(w.front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	if err := os.MkdirAll(filepath.Dir(w.supervisor()), 0o700); err != nil {
		t.Fatal(err)
	}

	w.setSupervisor("_PLUGIN_API_MAJOR = 1\n")

	return w
}

func (w *lifecycleWorld) supervisor() string {
	return filepath.Join(w.project, ".claude", "ccy", "claude-supervise.py")
}

// setSupervisor is the project's supervisor file holding text, or no file when text is empty.
func (w *lifecycleWorld) setSupervisor(text string) {
	w.t.Helper()

	if text == "" {
		if err := os.Remove(w.supervisor()); err != nil && !os.IsNotExist(err) {
			w.t.Fatal(err)
		}

		return
	}

	if err := rootfs.WriteFile(w.supervisor(), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func lifecycleEnv(extra ...string) []string {
	var env []string

	for _, pair := range os.Environ() {
		drop := false

		for _, prefix := range lcDroppedPrefixes {
			if strings.HasPrefix(pair, prefix) {
				drop = true
			}
		}

		if !drop {
			env = append(env, pair)
		}
	}

	return append(env, extra...)
}

// run runs body after the prelude, in the project, with args as $1 and up.
func (w *lifecycleWorld) run(body string, extraEnv []string, args ...string) bashResult {
	w.t.Helper()

	return w.bashIn(lcPrelude+body, lifecycleEnv(extraEnv...), append([]string{w.lib, w.front}, args...)...)
}

func TestLifecycleDurationsAreReadStrictly(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	for in, want := range map[string]string{
		"90m": "5400", "12h": "43200", "3d": "259200", "1d12h": "129600", "1h30m": "5400",
		"2d3h4m": "183840", "08h": "28800",
	} {
		got := w.run(`ccy_lifecycle_parse_duration "$1" test`, nil, in)
		if strings.TrimSpace(got.stdout) != want {
			t.Errorf("duration %q: %q, want %q (stderr %q)", in, got.stdout, want, got.stderr)
		}
	}

	for _, bad := range []string{
		"", "abc", "3 days", "1h1d", "5", "-5m", "1.5h", "12H", "3d!", "99999d", "1h30", " 3d", "3d ",
	} {
		got := w.run(`ccy_lifecycle_parse_duration "$1" --max-age`, nil, bad)
		if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "90m, 12h, 3d or 1d12h") {
			t.Errorf("duration %q: exit %d, stdout %q, stderr %q; want 1, nothing, and what is accepted",
				bad, got.code, got.stdout, got.stderr)
		}
	}

	for in, want := range map[string]string{"5400": "1h30m", "129600": "1d12h", "60": "1m", "2592000": "30d"} {
		got := w.run(`ccy_lifecycle_describe "$1"`, nil, in)
		if strings.TrimSpace(got.stdout) != want {
			t.Errorf("describe %ss: %q, want %q", in, got.stdout, want)
		}
	}
}

func TestLifecycleUntilIsTheNextTimeOfDay(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)
	now := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	at := func(day, hour, minute int) string {
		return strconv.FormatInt(time.Date(2026, 10, day, hour, minute, 0, 0, time.UTC).Unix(), 10)
	}

	for in, want := range map[string]string{
		"17:30": at(3, 17, 30), "09:05": at(4, 9, 5), "12:00": at(4, 12, 0), "12:01": at(3, 12, 1),
		"00:00": at(4, 0, 0), "23:59": at(3, 23, 59),
	} {
		got := w.run(`ccy_lifecycle_parse_until "$1" "$2"`, []string{"TZ=UTC"}, in, strconv.FormatInt(now.Unix(), 10))
		if strings.TrimSpace(got.stdout) != want {
			t.Errorf("--until %s: %q, want %q (stderr %q)", in, got.stdout, want, got.stderr)
		}
	}

	for _, bad := range []string{"", "25:00", "24:00", "9:05", "17:60", "1730", "17:5", "17:30:00", "17.30", "noon", " 17:30"} {
		got := w.run(`ccy_lifecycle_parse_until "$1" "$2"`, []string{"TZ=UTC"}, bad, strconv.FormatInt(now.Unix(), 10))
		if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "HH:MM") {
			t.Errorf("--until %q: exit %d, stdout %q, stderr %q; want 1, nothing, and what is accepted",
				bad, got.code, got.stdout, got.stderr)
		}
	}
}

func TestLifecycleOptionsAreValidatedAsAWhole(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	const off = "rc=0 age= run= until= dl= warn="

	refused := func(age, run, until, dl string) string {
		return fmt.Sprintf("rc=1 age=%s run=%s until=%s dl=%s warn=", age, run, until, dl)
	}

	for _, c := range []struct {
		name, want, said string
		args             []string
	}{
		{"nothing given: every feature is off", off, "", []string{"", "", ""}},
		{"--max-age 3d", "rc=0 age=259200 run= until= dl= warn=", "", []string{"3d", "", ""}},
		{"--max-age at the 30m floor", "rc=0 age=1800 run= until= dl= warn=", "", []string{"30m", "", ""}},
		{"--max-age at the 30d ceiling", "rc=0 age=2592000 run= until= dl= warn=", "", []string{"30d", "", ""}},
		{"--max-age below the floor", refused("", "", "", ""), "between 30m and 30d", []string{"29m", "", ""}},
		{"--max-age above the ceiling", refused("", "", "", ""), "", []string{"31d", "", ""}},
		{"--max-age 0m", refused("", "", "", ""), "", []string{"0m", "", ""}},
		{"--max-age garbage", refused("", "", "", ""), "", []string{"soon", "", ""}},
		{"--run-for 2h", "rc=0 age= run=7200 until= dl= warn=", "", []string{"", "2h", ""}},
		{"--run-for 1m is the floor", "rc=0 age= run=60 until= dl= warn=", "", []string{"", "1m", ""}},
		{"--run-for 0m", refused("", "", "", ""), "", []string{"", "0m", ""}},
		{"--run-for garbage", refused("", "", "", ""), "", []string{"", "later", ""}},
		{"--until 17:30", "rc=0 age= run= until=17:30 dl= warn=", "", []string{"", "", "17:30"}},
		{"--until garbage", refused("", "", "", ""), "", []string{"", "", "5pm"}},
		{"--run-for with --until", refused("", "", "", ""), "use one", []string{"", "2h", "17:30"}},
		{"--max-age with --run-for", "rc=0 age=259200 run=7200 until= dl= warn=", "", []string{"3d", "2h", ""}},
		{"a feature with --no-supervise", refused("259200", "", "", ""), "no-supervise", []string{"3d", "", "", "true"}},
		{"no feature with --no-supervise", off, "", []string{"", "", "", "true"}},
	} {
		got := w.run(lcValidate, nil, c.args...)
		if got.stdout != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}

		if !strings.Contains(got.stderr, c.said) {
			t.Errorf("%s: stderr %q does not say %q", c.name, got.stderr, c.said)
		}
	}
}

// A feature needs a supervisor that takes --plugin, and that is checked before any prompt.
func TestLifecycleNeedsTheProjectsSupervisorToTakeThePlugin(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	const status = "reset_env\nccy_lifecycle_validate_options \"$1\" \"$2\" \"$3\" false\necho $?\n"

	for _, c := range []struct {
		name       string
		supervisor string
		args       []string
		want       string
		said       string
	}{
		{"no supervisor: a feature is refused", "", []string{"3d", "", ""}, "1", "no hooks-daemon supervisor"},
		{"no supervisor: no feature is still fine", "", []string{"", "", ""}, "0", ""},
		{"a supervisor without the plugin API: --until is refused", "import argparse\n", []string{"", "", "17:30"}, "1", "upgrade the hooks daemon"},
		{"a supervisor on another plugin API major", "_PLUGIN_API_MAJOR = 2\n", []string{"3d", "", ""}, "1", "API 2"},
	} {
		w.setSupervisor(c.supervisor)

		got := w.run(status, nil, c.args...)
		if strings.TrimSpace(got.stdout) != c.want || !strings.Contains(got.stderr, c.said) {
			t.Errorf("%s: status %q, stderr %q; want %s and %q", c.name, got.stdout, got.stderr, c.want, c.said)
		}
	}

	w.setSupervisor("_PLUGIN_API_MAJOR = 2\n")

	got := w.run("reset_env\nCCY_CLAUDE_WRAPPER='python3 /elsewhere/claude-supervise.py --' \\\n"+
		"    ccy_lifecycle_validate_options 3d '' '' false 2>/dev/null\necho $?\n", nil)
	if strings.TrimSpace(got.stdout) != "0" {
		t.Errorf("a host CCY_CLAUDE_WRAPPER is left to the entrypoint to judge: status %q", got.stdout)
	}
}

// The host's own settings are defaults: an option beats them, and a bad one is refused by name.
func TestLifecycleHostDefaultsAreReadAndRefusedByName(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	run := func(setup, call string) bashResult {
		return w.run("reset_env\n"+setup+"\n"+call+"\n", nil)
	}

	age := `ccy_lifecycle_validate_options "$AGE_ARG" "" "" false 2>/dev/null` +
		"\nprintf 'age=%s' \"$CCY_LIFECYCLE_MAX_AGE_SECONDS\"\n"

	for _, c := range []struct{ name, setup, want string }{
		{"CCY_MAX_AGE is the default for --max-age", "export CCY_MAX_AGE=2d\nAGE_ARG=", "age=172800"},
		{"--max-age beats CCY_MAX_AGE", "export CCY_MAX_AGE=2d\nAGE_ARG=6h", "age=21600"},
	} {
		if got := run(c.setup, age); got.stdout != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}

	got := run("export CCY_MAX_AGE=forever", `ccy_lifecycle_validate_options "" "" "" false; echo "rc=$?"`)
	if !strings.Contains(got.stdout, "rc=1") || !strings.Contains(got.stderr, "CCY_MAX_AGE") {
		t.Errorf("a bad CCY_MAX_AGE: %q, stderr %q; want 1, naming the variable", got.stdout, got.stderr)
	}

	warn := "export CCY_RESTART_WARN_MINUTES=25\n"
	got = run(warn, `ccy_lifecycle_validate_options 3d "" "" false 2>/dev/null; printf 'warn=%s' "$CCY_LIFECYCLE_WARN_MINUTES"`)

	if got.stdout != "warn=25" {
		t.Errorf("CCY_RESTART_WARN_MINUTES reaches the plugin: %q", got.stdout)
	}

	got = run(warn, `ccy_lifecycle_validate_options "" "" "" false 2>/dev/null; printf 'rc=%s warn=%s' "$?" "${CCY_LIFECYCLE_WARN_MINUTES:-}"`)
	if got.stdout != "rc=0 warn=" {
		t.Errorf("a warning with no maximum age is ignored: %q", got.stdout)
	}

	for _, bad := range []string{"0", "241", "abc", "-3", "1000"} {
		got = run("export CCY_RESTART_WARN_MINUTES="+bad, `ccy_lifecycle_validate_options 3d "" "" false 2>/dev/null; echo $?`)
		if strings.TrimSpace(got.stdout) != "1" {
			t.Errorf("CCY_RESTART_WARN_MINUTES=%s: status %q, want 1", bad, got.stdout)
		}
	}

	got = run(`export CCY_RESTART_WARN_MINUTES=""`, `ccy_lifecycle_validate_options 3d "" "" false 2>/dev/null; echo $?`)
	if strings.TrimSpace(got.stdout) != "0" {
		t.Errorf("an empty CCY_RESTART_WARN_MINUTES means the default: status %q", got.stdout)
	}

	got = run("export CCY_RESTART_WARN_MINUTES=30", `ccy_lifecycle_validate_options 30m "" "" false; echo "rc=$?"`)
	if !strings.Contains(got.stdout, "rc=1") || !strings.Contains(got.stderr, "shorter than the maximum age") {
		t.Errorf("a warning as long as the maximum age: %q, stderr %q", got.stdout, got.stderr)
	}
}

// A relaunch keeps the deadline of the session it replaces, so --run-for does not restart at every
// relaunch.
func TestLifecycleARelaunchKeepsTheDeadline(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	got := w.run("reset_env\nexport CCY_RELAUNCH_DEADLINE_EPOCH=1790007200\n"+
		`ccy_lifecycle_validate_options 3d "" "" false 2>/dev/null`+"\n"+
		`printf 'dl=%s left=%s' "$CCY_LIFECYCLE_DEADLINE_EPOCH" "${CCY_RELAUNCH_DEADLINE_EPOCH:-gone}"`+"\n", nil)
	if got.stdout != "dl=1790007200 left=gone" {
		t.Errorf("the carried deadline is taken, and consumed: %q", got.stdout)
	}

	got = w.run("reset_env\nexport CCY_RELAUNCH_DEADLINE_EPOCH=1790007200\n"+
		`ccy_lifecycle_validate_options "" 3h "" false 2>/dev/null`+"\n"+
		`printf 'dl=%s run=%s' "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}" "$CCY_LIFECYCLE_RUN_FOR_SECONDS"`+"\n", nil)
	if got.stdout != "dl= run=10800" {
		t.Errorf("an explicit --run-for beats the carried deadline: %q", got.stdout)
	}

	got = w.run("reset_env\nexport CCY_RELAUNCH_DEADLINE_EPOCH=tomorrow\n"+
		`ccy_lifecycle_validate_options 3d "" "" false 2>/dev/null; echo $?`+"\n", nil)
	if strings.TrimSpace(got.stdout) != "1" {
		t.Errorf("a carried deadline that is not an epoch: status %q, want 1", got.stdout)
	}
}

func TestLifecycleFinalizeResolvesTheDeadlineAtLaunch(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)
	now := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)

	got := w.run(`reset_env
ccy_lifecycle_validate_options 3d 2h "" false 2>/dev/null
ccy_lifecycle_finalize 1790000000 2>"$FINAL_ERR"
printf 'deadline=%s\n' "$CCY_LIFECYCLE_DEADLINE_EPOCH"
printf 'said=%s\n' "$(cat "$FINAL_ERR")"
first="$CCY_LIFECYCLE_LAUNCH_ID"
ccy_lifecycle_finalize 1790000001 2>/dev/null
[ "$first" != "$CCY_LIFECYCLE_LAUNCH_ID" ] && echo different || echo same
[[ "$CCY_LIFECYCLE_LAUNCH_ID" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{7,63}$ ]] && echo shape-ok || echo shape-bad
`, []string{"FINAL_ERR=" + filepath.Join(w.scratch, "final.err")})

	for _, want := range []string{"deadline=1790007200", "different", "shape-ok"} {
		if !strings.Contains(got.stdout, want+"\n") {
			t.Errorf("finalize with --max-age and --run-for: no %q in %q", want, got.stdout)
		}
	}

	if !strings.Contains(got.stdout, "Session limits: restart after 3d; deadline at ") {
		t.Errorf("it says what is in force: %q", got.stdout)
	}

	got = w.run("reset_env\n"+`ccy_lifecycle_validate_options "" "" 09:05 false 2>/dev/null`+"\n"+
		`TZ=UTC ccy_lifecycle_finalize "$1" 2>/dev/null; printf %s "$CCY_LIFECYCLE_DEADLINE_EPOCH"`+"\n",
		nil, strconv.FormatInt(now.Unix(), 10))

	want := strconv.FormatInt(time.Date(2026, 10, 4, 9, 5, 0, 0, time.UTC).Unix(), 10)
	if got.stdout != want {
		t.Errorf("--until is resolved at launch: %q, want %q", got.stdout, want)
	}

	got = w.run(`reset_env
ccy_lifecycle_validate_options "" "" "" false 2>/dev/null
ccy_lifecycle_finalize 1790000000 2>&1
printf 'deadline=[%s]' "${CCY_LIFECYCLE_DEADLINE_EPOCH:-}"
`, nil)

	if got.stdout != "deadline=[]" {
		t.Errorf("no option: nothing is announced and no deadline is set: %q", got.stdout)
	}
}

// The registry keeps --max-age across a relaunch and drops --run-for and --until, which would restart
// the clock.
func TestLifecycleARelaunchKeepsMaxAgeAndDropsRunForAndUntil(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)

	for flag, want := range map[string]string{"--max-age": "keep-value", "--run-for": "drop-value", "--until": "drop-value"} {
		got := w.run(`ccy_registry_flag_class "$1"`, nil, flag)
		if strings.TrimSpace(got.stdout) != want {
			t.Errorf("%s is classed %q, want %q", flag, got.stdout, want)
		}
	}

	relaunch := `ccy_restart_relaunch_args "$@" | tr '\0' '|' | awk '{sub(/\|$/, ""); print}'`
	sid := lcSessionID

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a relaunch keeps --max-age and drops --run-for", []string{sid, "--token", "work", "--max-age", "3d", "--run-for", "2h", "-c"}, "--max-age|3d|--resume|" + sid},
		{"--until is dropped too", []string{sid, "--until", "17:30", "--max-age", "3d"}, "--max-age|3d|--resume|" + sid},
		{"the value of --run-for is not an opening message", []string{sid, "--run-for", "2h"}, "--resume|" + sid},
	} {
		if got := w.run(relaunch, nil, c.args...); strings.TrimSpace(got.stdout) != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}
}

// lcRelaunch is what became of the request and the marker after the launcher's own restart handler
// ran against a valid request.
type lcRelaunch struct {
	status, record string
}

// relaunch runs the launcher's ccy_handle_restart_exit, lifted out of the launcher so the text under
// test is the text that ships, with the update, the front and the engine stubbed, and a valid request
// in a project of its own. deadline is the carried deadline ("" for none).
func (w *lifecycleWorld) relaunch(name, deadline string, origArgs ...string) lcRelaunch {
	w.t.Helper()

	launcher := fileText(w.t, filepath.Join(w.lib, "claude-yolo"))
	handler := "ccy_handle_restart_exit() {" + between(w.t, launcher, "\nccy_handle_restart_exit() {", "\n}\n") + "\n}\n"
	proj := filepath.Join(w.scratch, "proj-"+name)
	cache := filepath.Join(w.scratch, "cache-"+name)
	stub := filepath.Join(w.scratch, "stub")
	bin := filepath.Join(w.scratch, "bin")
	record := filepath.Join(w.scratch, name+".record")
	state := filepath.Join(proj, ".claude", "ccy", "state")

	for _, dir := range []string{state, cache, stub, bin, filepath.Join(w.scratch, "cfg-"+name)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			w.t.Fatal(err)
		}
	}

	now := lcNow
	files := map[string]string{
		filepath.Join(state, "restart-request.json"): fmt.Sprintf(`{"session_id": %q, "reason": "max age", "requested_at": %s}`, lcSessionID, now),
		filepath.Join(state, "restarted.json"):       fmt.Sprintf(`{"session_id": %q, "requested_at": %s}`, lcSessionID, now),
		filepath.Join(w.scratch, "handler.bash"):     handler,
		filepath.Join(w.scratch, "update-stub.bash"): w.updateStub(),
	}

	for path, text := range files {
		if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	stubs := map[string]string{
		filepath.Join(stub, "claude-yolo"): "#!/usr/bin/env bash\n" +
			`[ "${1:-}" != --checkout-file ] || exec "` + w.front + `/claude-yolo" "$@"` + "\n" +
			"{\n    printf 'argv=%s\\n' \"$*\"\n    printf 'deadline=%s\\n' \"${CCY_RELAUNCH_DEADLINE_EPOCH:-unset}\"\n} >\"$STUB_RECORD\"\n",
		filepath.Join(bin, "ccy-teams"): "#!/usr/bin/env bash\ncat\n",
		filepath.Join(bin, "date"): "#!/usr/bin/env bash\n" +
			`[ "${1:-}" != "+%s" ] || { echo ` + lcNow + "; exit 0; }\n" + `exec "$REAL_DATE" "$@"` + "\n",
	}

	realDate, err := exec.LookPath("date")
	if err != nil {
		w.t.Fatal(err)
	}

	for path, text := range stubs {
		if err := rootfs.WriteFile(path, []byte(text), 0o755); err != nil {
			w.t.Fatal(err)
		}
	}

	script := `cd "$PROJ" || exit 99
source "$WORK/handler.bash"
export SCRIPT_DIR="$WORK/stub" CCY_LAUNCHER_PATH="$WORK/stub/claude-yolo" VERSION_CHECK_CACHE="$CACHE" IMAGE_NAME="img:tag"
export STUB_RECORD="$RECORD" PATH="$WORK/bin:$PATH" CONFIG_TEMP="$WORK/cfg-$NAME"
CCY_ORIG_ARGS=("$@")
export CCY_ORIG_ARGS
source "$WORK/update-stub.bash"
CCY_LIFECYCLE_DEADLINE_EPOCH="$DEADLINE" ccy_handle_restart_exit
`
	got := w.bashIn(lcPrelude+script, lifecycleEnv("PROJ="+proj, "WORK="+w.scratch, "CACHE="+cache, "RECORD="+record,
		"NAME="+name, "DEADLINE="+deadline, "REAL_DATE="+realDate), append([]string{w.lib, w.front}, origArgs...)...)

	state1, state2 := "gone", "gone"
	if _, err := os.Stat(filepath.Join(state, "restart-request.json")); err == nil {
		state1 = "present"
	}

	if _, err := os.Stat(filepath.Join(state, "restarted.json")); err == nil {
		state2 = "kept"
	}

	return lcRelaunch{
		status: fmt.Sprintf("rc=%d request=%s restarted.json=%s", got.code, state1, state2),
		record: strings.ReplaceAll(strings.TrimSuffix(fileText(w.t, record), "\n"), "\n", "|"),
	}
}

// updateStub is what the handler turns into the relaunch's choices: a token file, no keys, no network
// and a restart history inside the case's own cache; the update and the image build lock just run.
func (w *lifecycleWorld) updateStub() string {
	w.t.Helper()

	sentinel := regexp.MustCompile(`(?m)^readonly SSH_AGENT_SENTINEL="([^"]*)"`).
		FindStringSubmatch(fileText(w.t, filepath.Join(w.lib, "lib", "ssh-handling.bash")))
	if sentinel == nil {
		w.t.Fatal("lib/ssh-handling.bash has no SSH_AGENT_SENTINEL")
	}

	return `update_claude_inplace() { return 0; }
ccy_image_build_locked() { while [ "$1" != -- ]; do shift; done; shift; "$@"; }
cleanup() { :; }
SSH_AGENT_SENTINEL="` + sentinel[1] + `"
SELECTED_TOKEN="` + filepath.Join(w.scratch, "token") + `"
GITHUB_SSH_443=0
SSH_KEYS=()
NO_NETWORK_MODE=false
AUTO_CONNECT_NETWORK=""
RESTORE_SSH_PASSPHRASE_FILE=""
CCY_RESTART_HISTORY_DIR="$VERSION_CHECK_CACHE/restart-history"
`
}

func TestLifecycleTheRestartHandOffCarriesTheDeadlineAndDropsRunFor(t *testing.T) {
	t.Parallel()

	w := newLifecycleWorld(t)
	token := filepath.Join(w.scratch, "token")

	got := w.relaunch("a", "1790007200", "--max-age", "3d", "--run-for", "2h")
	if want := "rc=0 request=gone restarted.json=kept"; got.status != want {
		t.Errorf("a restart consumes the request and leaves restarted.json for the next supervisor: %q, want %q", got.status, want)
	}

	want := "argv=--token " + token + " --no-ssh --max-age 3d --resume " + lcSessionID + "|deadline=1790007200"
	if got.record != want {
		t.Errorf("the relaunch carries the deadline and drops --run-for: %q, want %q", got.record, want)
	}

	got = w.relaunch("b", "", "--max-age", "3d")
	if want := "argv=--token " + token + " --no-ssh --max-age 3d --resume " + lcSessionID + "|deadline=unset"; got.record != want {
		t.Errorf("without a deadline nothing is carried: %q, want %q", got.record, want)
	}

	for name, path := range map[string]string{"the launcher": "claude-yolo", "the library": "lib/restart-request.bash"} {
		code := 0

		for line := range strings.SplitSeq(fileText(t, filepath.Join(w.lib, path)), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "restarted.json") {
				code++
			}
		}

		if code != 0 {
			t.Errorf("outside comments %s touches restarted.json on %d lines", name, code)
		}
	}
}

// The launcher and the image carry the options: parsed, documented, passed into the container and
// validated before the container starts.
func TestLifecycleTheLauncherAndTheImageCarryTheOptions(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	count := strings.Count
	matches := func(text, pattern string) int { return len(regexp.MustCompile(pattern).FindAllString(text, -1)) }

	type wiring struct {
		what      string
		got, want int
	}

	checks := []wiring{
		{"the entrypoint hands the session's command to ccy-start-claude", count(entrypoint, `exec /usr/local/bin/_ccy-start-claude "$@"`), 1},
		{"the launcher sources the library", count(launcher, `source "$SCRIPT_DIR/lib/session-lifecycle.bash"`), 1},
		{"the launcher lists the library in CCY_LIBS", matches(launcher, `(?m)^CCY_LIBS=\(.* session-lifecycle( |\))`), 1},
		{"the unknown-flag suggestion list knows the new flags", matches(launcher, `(?m)^\s+--max-age --run-for --until$`), 1},
		{
			"the launcher validates the options after parsing",
			count(launcher, `ccy_lifecycle_validate_options "$OPT_MAX_AGE" "$OPT_RUN_FOR" "$OPT_UNTIL" "$NO_SUPERVISE_MODE" || exit 1`), 1,
		},
		{"the launcher resolves the deadline just before the container starts", count(launcher, "ccy_lifecycle_finalize || exit 1"), 1},
		{"the Dockerfile ships the plugin directory", count(dockerfile, "COPY supervisor-plugins/ /opt/claude-yolo/supervisor-plugins/"), 1},
		{
			"the plugin directory is root owned, directory 755, file 644",
			matches(dockerfile, `chown -R root:root /opt/claude-yolo/supervisor-plugins|chmod 755 /opt/claude-yolo/supervisor-plugins|chmod 644 /opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py`), 3,
		},
	}

	for _, flag := range []string{"--max-age", "--run-for", "--until"} {
		checks = append(checks,
			wiring{"the launcher parses " + flag, count(launcher, `elif [ "$arg" = "`+flag+`" ]; then`), 1},
			wiring{"the launcher help documents " + flag, matches(launcher, `(?m)^  `+regexp.QuoteMeta(flag)+` `), 1},
		)
	}

	for _, name := range []string{
		"CCY_LIFECYCLE_LAUNCH_ID", "CCY_LIFECYCLE_MAX_AGE_SECONDS", "CCY_LIFECYCLE_DEADLINE_EPOCH", "CCY_LIFECYCLE_WARN_MINUTES",
	} {
		checks = append(checks, wiring{"the launcher passes " + name + " into the container", count(launcher, `-e "`+name+`=`), 1})
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: found %d, want %d", c.what, c.got, c.want)
		}
	}

	if !strings.Contains(entrypoint, "export CCY_CLAUDE_WRAPPER CCY_SUPERVISOR_PATH CCY_NO_SUPERVISOR CCY_LIFECYCLE_MAX_AGE_SECONDS CCY_LIFECYCLE_DEADLINE_EPOCH") {
		t.Error("the entrypoint does not export the lifecycle settings a project's ccy.env may set to ccy-start-claude")
	}

	version := regexp.MustCompile(`(?m)^LABEL claude-yolo-version="(\d+\.\d+)[\d.]*"`).FindStringSubmatch(dockerfile)
	required := regexp.MustCompile(`(?m)^REQUIRED_CONTAINER_VERSION="(\d+\.\d+)[\d.]*"`).FindStringSubmatch(launcher)

	if version == nil || required == nil || version[1] != required[1] {
		t.Errorf("the Dockerfile label %v and REQUIRED_CONTAINER_VERSION %v must agree", version, required)
	}

	plugin := fileText(t, filepath.Join(launcherDir(t), "supervisor-plugins", "ccy_lifecycle.py"))
	if plugin == "" {
		t.Fatal("the plugin source supervisor-plugins/ccy_lifecycle.py is missing or empty")
	}

	major := regexp.MustCompile(`(?m)^CCY_LIFECYCLE_PLUGIN_API_MAJOR=(\d+)`).
		FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "lib", "session-lifecycle.bash")))
	declared := regexp.MustCompile(`(?m)^PLUGIN_API = (\d+)$`).FindStringSubmatch(plugin)

	if major == nil || declared == nil || major[1] != declared[1] {
		t.Errorf("the host probes for plugin API %v, the plugin declares %v", major, declared)
	}

	libs, err := filepath.Glob(filepath.Join(launcherDir(t), "lib", "*.bash"))
	if err != nil || len(libs) < 11 {
		t.Errorf("the library check found %d libraries (error %v), want at least 11", len(libs), err)
	}
}
