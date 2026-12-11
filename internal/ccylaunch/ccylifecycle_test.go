package ccylaunch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// The ccy-lifecycle supervisor plugin (supervisor-plugins/ccy_lifecycle.py): the maximum session
// age, the deadline notice and the first-join relaunch. The plugin is a Python module the
// supervisor loads, so each test hands a scripted sequence (half started, session idle at a time,
// files written) to a small driver that loads the real module against a minimal fake of the
// supervisor's API and prints what each step gave.

const lifecycleDriver = `import dataclasses, importlib.util, json, os, pathlib, shutil, stat, sys

plugin, state_dir, mount = sys.argv[1], pathlib.Path(sys.argv[2]), pathlib.Path(sys.argv[3])
spec = importlib.util.spec_from_file_location("ccy_lifecycle_under_test", plugin)
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


@dataclasses.dataclass(frozen=True)
class ExitForRestart:
    reason: str


@dataclasses.dataclass(frozen=True)
class Notify:
    kind: str
    minutes: int | None = None


@dataclasses.dataclass(frozen=True)
class Tick:
    now: float
    session_id: str | None


class Api:
    api_version = (1, 0)
    ExitForRestart = ExitForRestart
    Notify = Notify
    RESTART_SOON = "restart-soon"
    DEADLINE_REACHED = "deadline-reached"

    def __init__(self, state_dir):
        self.state_dir = state_dir
        self.audit_lines = []

    def session_id(self):
        return "sess-test"

    def status(self, text, level="info", ttl=5.0):
        return None

    def audit(self, message):
        self.audit_lines.append(message)


def render(result):
    if result is None:
        return None
    if isinstance(result, Notify):
        return {"notify": result.kind, "minutes": result.minutes}
    return {"exit": result.reason}


api = Api(state_dir)
halves = {}
bases = {"state": state_dir, "mount": mount}
results = []
for op in json.load(sys.stdin):
    kind = op["op"]
    try:
        if kind == "half":
            half = module.create_worker_half(api, environ=op["env"], clock=lambda now=op["now"]: float(now))
            halves[op["id"]] = half
            if op.get("start", True):
                half.on_start()
            result = {"ok": True}
        elif kind == "clear":
            for base in (state_dir, mount):
                for entry in base.iterdir():
                    if entry.is_dir():
                        shutil.rmtree(entry)
                    else:
                        entry.unlink()
            result = {"ok": True}
        elif kind == "start":
            halves[op["id"]].on_start()
            result = {"ok": True}
        elif kind == "plain":
            half = module.create_worker_half(api)
            result = {"callable": callable(half.on_start) and callable(half.on_idle), "name": half.name, "version": half.version}
        elif kind == "idle":
            result = render(halves[op["id"]].on_idle(Tick(float(op["now"]), op.get("session"))))
        elif kind == "setenv":
            halves[op["id"]]._environ = op["env"]
            result = {"ok": True}
        elif kind == "audit":
            result = list(api.audit_lines)
        elif kind == "const":
            result = getattr(module, op["name"])
        elif kind == "write":
            path = bases[op["base"]] / op["name"]
            path.write_text(op["text"], encoding="utf-8")
            if "age" in op:
                stamp = op["now"] - op["age"]
                os.utime(path, (stamp, stamp))
            result = {"ok": True}
        elif kind == "mkdir":
            (bases[op["base"]] / op["name"]).mkdir()
            result = {"ok": True}
        elif kind == "remove":
            (bases[op["base"]] / op["name"]).unlink()
            result = {"ok": True}
        elif kind == "symlink":
            (bases[op["base"]] / op["name"]).symlink_to(bases[op["base"]] / op["target"])
            result = {"ok": True}
        elif kind == "list":
            result = sorted(p.name for p in bases[op["base"]].iterdir())
        elif kind == "read":
            path = bases[op["base"]] / op["name"]
            result = {"exists": path.exists()}
            if path.exists():
                result["mode"] = stat.S_IMODE(os.stat(path).st_mode)
                result["text"] = path.read_text(encoding="utf-8")
        else:
            raise SystemExit("unknown op " + kind)
    except ValueError as error:
        result = {"error": "ValueError: " + str(error)}
    results.append(result)
json.dump(results, sys.stdout)
`

const (
	lifecycleT0      = 1_790_000_000
	lifecycleMinute  = 60
	launchA          = "launch-1700000000-111"
	launchB          = "launch-1700009999-222"
	sessionKeyOthers = "sess-other"
)

type lcOp = map[string]any

type lcWorld struct {
	t           *testing.T
	state, mnt  string
	driver, src string
}

func newLifecycleWorld(t *testing.T) *lcWorld {
	t.Helper()

	root := t.TempDir()
	w := &lcWorld{
		t: t, state: filepath.Join(root, "state"), mnt: filepath.Join(root, "membership"), driver: filepath.Join(root, "drive.py"),
		src: filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "supervisor-plugins", "ccy_lifecycle.py"),
	}

	for _, d := range []string{w.state, w.mnt} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(w.driver, []byte(lifecycleDriver), 0o600); err != nil {
		t.Fatal(err)
	}

	fileText(t, w.src)

	return w
}

// run plays the steps as a scenario of its own, on empty state, in one driver process and returns
// what each gave.
func (w *lcWorld) run(ops ...lcOp) []any {
	w.t.Helper()

	script, err := json.Marshal(append([]lcOp{{"op": "clear"}}, ops...))
	if err != nil {
		w.t.Fatal(err)
	}

	res := runLibStdin(w.t, w.state, nil, nil, "exec python3 -I \"$1\" \"$2\" \"$3\" \"$4\"\n", string(script), w.driver, w.src, w.state, w.mnt)
	if res.code != 0 {
		w.t.Fatalf("the plugin driver failed (%d): %s", res.code, res.stderr)
	}

	var out []any
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		w.t.Fatalf("the driver's answer is not JSON: %v\n%s", err, res.stdout)
	}

	return out[1:]
}

func (w *lcWorld) last(ops ...lcOp) any {
	w.t.Helper()

	out := w.run(ops...)

	return out[len(out)-1]
}

func environ(kv ...any) map[string]string {
	env := map[string]string{"CCY_LIFECYCLE_LAUNCH_ID": launchA}

	for i := 0; i+1 < len(kv); i += 2 {
		env[fmt.Sprint(kv[i])] = fmt.Sprint(kv[i+1])
	}

	return env
}

func half(id string, env map[string]string, now float64) lcOp {
	return lcOp{"op": "half", "id": id, "env": env, "now": now}
}

func idle(id string, now float64) lcOp {
	return lcOp{"op": "idle", "id": id, "now": now, "session": "sess-test"}
}

func idleAs(id string, now float64, session any) lcOp {
	return lcOp{"op": "idle", "id": id, "now": now, "session": session}
}

func put(base, name, text string) lcOp {
	return lcOp{"op": "write", "base": base, "name": name, "text": text}
}

func readFile(name string) lcOp { return lcOp{"op": "read", "base": "state", "name": name} }

// as is a driver answer of the type the test expects, or a failed test.
func as[T any](t *testing.T, v any) T {
	t.Helper()

	got, ok := v.(T)
	if !ok {
		t.Fatalf("the driver answered %v (%T), not the expected type", v, v)
	}

	return got
}

// what summarises a step's answer.
func what(r any) string {
	if r == nil {
		return "None"
	}

	m, ok := r.(map[string]any)
	if !ok {
		return fmt.Sprint(r)
	}

	switch {
	case m["notify"] != nil && m["minutes"] != nil:
		return fmt.Sprintf("%s %v", m["notify"], m["minutes"])
	case m["notify"] != nil:
		return fmt.Sprint(m["notify"])
	case m["exit"] != nil:
		return "exit"
	case m["error"] != nil:
		return "error"
	}

	return "ok"
}

func (w *lcWorld) expect(label string, want string, got any) {
	w.t.Helper()

	if what(got) != want {
		w.t.Errorf("%s: got %s (%v), want %s", label, what(got), got, want)
	}
}

func TestThePluginFollowsTheSupervisorsContract(t *testing.T) {
	w := newLifecycleWorld(t)

	plain := as[map[string]any](t, w.last(lcOp{"op": "plain"}))
	if plain["name"] != "ccy-lifecycle" || plain["callable"] != true || plain["version"] == "" {
		t.Errorf("the half is made with the api alone and named: %v", plain)
	}

	if got := w.last(lcOp{"op": "const", "name": "PLUGIN_API"}); got != float64(1) {
		t.Errorf("the plugin declares API major one: %v", got)
	}

	allowed := map[string]bool{
		"__future__": true, "collections": true, "dataclasses": true, "hashlib": true, "json": true, "math": true, "os": true, "pathlib": true,
		"re": true, "stat": true, "tempfile": true, "time": true, "typing": true,
	}

	for _, line := range strings.Split(fileText(t, w.src), "\n") {
		if s := strings.TrimSpace(line); strings.HasPrefix(s, "import ") || strings.HasPrefix(s, "from ") {
			if top := strings.Split(strings.Fields(s)[1], ".")[0]; !allowed[top] {
				t.Errorf("the plugin is standard library only: %s", s)
			}
		}
	}

	out := w.run(
		lcOp{"op": "half", "id": "h", "env": environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 7200), "now": float64(lifecycleT0), "start": false},
		idle("h", lifecycleT0+10_000_000), lcOp{"op": "list", "base": "state"})
	w.expect("on_idle before on_start does nothing", "None", out[1])

	if len(as[[]any](t, out[2])) != 0 {
		t.Errorf("on_idle before on_start wrote state: %v", out[2])
	}

	out = w.run(
		half("h", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 7200), lifecycleT0),
		idle("h", lifecycleT0+7200),
		lcOp{"op": "setenv", "id": "h", "env": environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", "junk")},
		lcOp{"op": "start", "id": "h"}, idle("h", lifecycleT0+7300))
	w.expect("a half that was ready asks for the restart", "exit", out[1])
	w.expect("an invalid environment fails loudly at a restart of the half", "error", out[3])
	w.expect("and leaves it off, not half configured", "None", out[4])
}

func TestAnythingInvalidFailsLoudlyAtStart(t *testing.T) {
	w := newLifecycleWorld(t)

	bad := []map[string]string{
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "abc"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "-5"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "1.5"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "٣٠٠"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "60"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": fmt.Sprint(31 * 86400)},
		{"CCY_LIFECYCLE_DEADLINE_EPOCH": "tomorrow"},
		{"CCY_LIFECYCLE_DEADLINE_EPOCH": "0"},
		{"CCY_LIFECYCLE_WARN_MINUTES": "0"},
		{"CCY_LIFECYCLE_WARN_MINUTES": "241"},
		{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "1800", "CCY_LIFECYCLE_WARN_MINUTES": "30"},
	}

	for _, extra := range bad {
		env := environ()
		for k, v := range extra {
			env[k] = v
		}

		w.expect(fmt.Sprint(extra), "error", w.last(half("h", env, lifecycleT0)))
	}

	w.expect("a feature without a launch id", "error",
		w.last(half("h", map[string]string{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "7200"}, lifecycleT0)))

	for _, id := range []string{"../x", "a b", strings.Repeat("x", 200), "ab", "launch/../../etc"} {
		w.expect("launch id "+id, "error",
			w.last(half("h", map[string]string{"CCY_LIFECYCLE_MAX_AGE_SECONDS": "7200", "CCY_LIFECYCLE_LAUNCH_ID": id}, lifecycleT0)))
	}

	out := w.run(half("a", environ(), lifecycleT0), idle("a", lifecycleT0+10_000_000), lcOp{"op": "list", "base": "state"},
		half("b", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", "", "CCY_LIFECYCLE_DEADLINE_EPOCH", "", "CCY_LIFECYCLE_WARN_MINUTES", ""), lifecycleT0),
		idle("b", lifecycleT0+10_000_000))
	w.expect("nothing configured is off", "None", out[1])
	w.expect("empty values count as absent", "None", out[4])

	if len(as[[]any](t, out[2])) != 0 {
		t.Errorf("nothing configured writes no state: %v", out[2])
	}
}

func TestTheMaximumAgeWarnsOnceThenAsksForARestart(t *testing.T) {
	w := newLifecycleWorld(t)
	maxAge := float64(3 * 3600)
	env := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 3*3600)

	out := w.run(half("h", env, lifecycleT0),
		idle("h", lifecycleT0+60), idle("h", lifecycleT0+maxAge-10*lifecycleMinute-1),
		idle("h", lifecycleT0+maxAge-10*lifecycleMinute), idle("h", lifecycleT0+maxAge-5*lifecycleMinute),
		idle("h", lifecycleT0+maxAge), idle("h", lifecycleT0+maxAge+30), lcOp{"op": "audit"})
	w.expect("quiet before the warning window", "None", out[1])
	w.expect("quiet one second before the window", "None", out[2])
	w.expect("warns ten minutes before", "restart-soon 10", out[3])
	w.expect("warns once", "None", out[4])
	w.expect("exits for restart at max age", "exit", out[5])

	reason := as[string](t, as[map[string]any](t, out[5])["exit"])
	if len(reason) >= 120 || strings.ContainsAny(reason, "\n\t") {
		t.Errorf("the reason is one short printable line: %q", reason)
	}

	if !equalAny(out[5], out[6]) {
		t.Errorf("repeated exit requests are idempotent: %v %v", out[5], out[6])
	}

	if n := strings.Count(strings.Join(anyStrings(out[7]), "\n"), "restart requested"); n != 1 {
		t.Errorf("the audit trail records the request %d times, want once", n)
	}

	w.expect("a session busy through the window restarts at its first idle after max age", "exit",
		w.last(half("h", env, lifecycleT0), idle("h", lifecycleT0+maxAge+5*3600)))
	w.expect("a late first ask inside the window clamps the minutes", "restart-soon 4",
		w.last(half("h", env, lifecycleT0), idle("h", lifecycleT0+maxAge-3*lifecycleMinute-30)))

	custom := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 3*3600, "CCY_LIFECYCLE_WARN_MINUTES", 25)
	out = w.run(half("h", custom, lifecycleT0), idle("h", lifecycleT0+maxAge-26*lifecycleMinute), idle("h", lifecycleT0+maxAge-25*lifecycleMinute))
	w.expect("a custom lead: quiet before it", "None", out[1])
	w.expect("a custom lead: warns at it", "restart-soon 25", out[2])
}

func equalAny(a, b any) bool {
	x, err := json.Marshal(a)
	if err != nil {
		return false
	}

	y, err := json.Marshal(b)
	if err != nil {
		return false
	}

	return string(x) == string(y)
}

func anyStrings(v any) []string {
	var out []string

	list, ok := v.([]any)
	if !ok {
		return []string{fmt.Sprintf("not a list: %v", v)}
	}

	for _, e := range list {
		out = append(out, fmt.Sprint(e))
	}

	return out
}

func TestTheClockIsPersistedPerLaunchAndSurvivesAReload(t *testing.T) {
	w := newLifecycleWorld(t)
	maxAge := float64(2 * 3600)
	env := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600)
	warnAt := lifecycleT0 + maxAge - 10*lifecycleMinute

	out := w.run(half("h", env, lifecycleT0), readFile("lifecycle-"+launchA+".json"))
	state := as[map[string]any](t, out[1])
	stateText := as[string](t, state["text"])

	if state["mode"] != float64(0o600) || !strings.Contains(stateText, `"started_at": 1790000000`) || !strings.Contains(stateText, launchA) {
		t.Errorf("the start time is persisted per launch with a private mode: %v", state)
	}

	out = w.run(half("h", env, lifecycleT0), half("h", env, lifecycleT0+3000), readFile("lifecycle-"+launchA+".json"), idle("h", lifecycleT0+maxAge))
	if !strings.Contains(as[string](t, as[map[string]any](t, out[2])["text"]), `"started_at": 1790000000`) {
		t.Errorf("a worker hot reload resets the clock: %v", out[2])
	}

	w.expect("the reloaded half still restarts on the first clock", "exit", out[3])

	out = w.run(half("h", env, lifecycleT0), idle("h", warnAt), half("h", env, warnAt+5), idle("h", warnAt+10))
	w.expect("the first half warns", "restart-soon 10", out[1])
	w.expect("a hot reload does not repeat the warning", "None", out[3])

	later := lifecycleT0 + maxAge + 100
	out = w.run(half("a", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600), lifecycleT0), idle("a", warnAt),
		half("b", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600, "CCY_LIFECYCLE_LAUNCH_ID", launchB), later),
		idle("b", later+60), idle("b", later+maxAge-10*lifecycleMinute))
	w.expect("a new container starts quiet", "None", out[3])
	w.expect("a new container warns on its own clock", "restart-soon 10", out[4])
}

func TestARunningContainersOwnFileIsNeverPrunedHoweverOld(t *testing.T) {
	w := newLifecycleWorld(t)
	window := as[float64](t, w.last(lcOp{"op": "const", "name": "PRUNE_AFTER_SECONDS"}))
	name := "lifecycle-" + launchA + ".json"
	text := `{"launch_id": "` + launchA + `", "started_at": 1000.0, "restart_warned": false, "deadline_notified": null}`

	out := w.run(lcOp{"op": "write", "base": "state", "name": name, "text": text, "age": window + 1, "now": float64(lifecycleT0)},
		half("h", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600), lifecycleT0), readFile(name))

	if got := as[string](t, as[map[string]any](t, out[2])["text"]); !strings.Contains(got, `"started_at": 1000.0`) {
		t.Errorf("the container's own old file was pruned and its clock restarted: %s", got)
	}
}

func TestAStateFileThatCannotBeTrustedIsAnErrorNotAReset(t *testing.T) {
	w := newLifecycleWorld(t)
	env := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600)
	name := "lifecycle-" + launchA + ".json"

	for _, c := range []struct{ label, text string }{
		{"unreadable state", "{not json"},
		{"wrong types", `{"launch_id": "` + launchA + `", "started_at": "yesterday"}`},
		{"a boolean start time", `{"launch_id": "` + launchA + `", "started_at": true}`},
		{"a flag that is not a boolean", `{"launch_id": "` + launchA + `", "started_at": 1790000000, "restart_warned": "yes"}`},
		{"a notified deadline that is a boolean", `{"launch_id": "` + launchA + `", "started_at": 1790000000, "deadline_notified": true}`},
		{"not an object", `[1, 2]`},
		{"a state file naming another launch", `{"launch_id": "` + launchB + `", "started_at": 1790000000}`},
	} {
		w.expect(c.label, "error", w.last(put("state", name, c.text), half("h", env, lifecycleT0)))
	}
}

func TestConcurrentContainersOfAProjectKeepTheirOwnClocksAndNotices(t *testing.T) {
	w := newLifecycleWorld(t)
	maxAge := float64(2 * 3600)
	a, b := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600), environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600, "CCY_LIFECYCLE_LAUNCH_ID", launchB)

	out := w.run(half("a", a, lifecycleT0), half("b", b, lifecycleT0+1000), half("a", a, lifecycleT0+2000), half("b", b, lifecycleT0+3000),
		idle("a", lifecycleT0+maxAge), idle("b", lifecycleT0+maxAge), idle("b", lifecycleT0+1000+maxAge))
	w.expect("a keeps its own start after b began", "exit", out[4])
	w.expect("b has not reached its own age", "None", out[5])
	w.expect("b restarts at its own age", "exit", out[6])

	warnAt := lifecycleT0 + maxAge - 10*lifecycleMinute
	out = w.run(half("a", a, lifecycleT0), half("b", b, lifecycleT0), idle("a", warnAt), half("b", b, warnAt), idle("b", warnAt))
	w.expect("one container's warning does not silence the other", "restart-soon 10", out[4])

	deadline := lifecycleT0 + 3600
	envA, envB := environ("CCY_LIFECYCLE_DEADLINE_EPOCH", deadline), environ("CCY_LIFECYCLE_DEADLINE_EPOCH", deadline, "CCY_LIFECYCLE_LAUNCH_ID", launchB)
	out = w.run(half("a", envA, lifecycleT0), half("b", envB, lifecycleT0), idleAs("a", float64(deadline), "sess-test"), idleAs("b", float64(deadline+5), sessionKeyOthers))
	w.expect("two sessions with the same deadline are each told (first)", "deadline-reached", out[2])
	w.expect("two sessions with the same deadline are each told (second)", "deadline-reached", out[3])
}

func TestOnlyThePluginsOwnStaleFilesArePruned(t *testing.T) {
	w := newLifecycleWorld(t)
	window := as[float64](t, w.last(lcOp{"op": "const", "name": "PRUNE_AFTER_SECONDS"}))
	longest := as[float64](t, w.last(lcOp{"op": "const", "name": "MAX_AGE_MAX_SECONDS"}))

	if window <= longest {
		t.Errorf("the window %v must outlast the longest session %v", window, longest)
	}

	key := strings.Repeat("a", 32)
	stale := []string{"lifecycle-" + launchB + ".json", "deadline-1789999901-" + key + ".json", "lifecycle-" + launchB + ".json.tmp.4242"}
	live := []string{"lifecycle-launch-1700000000-333.json", "deadline-1790000000-" + strings.Repeat("b", 32) + ".json"}
	foreign := []string{"notes.txt", "lifecycle.json", "other.json"}

	var ops []lcOp

	for _, n := range stale {
		ops = append(ops, lcOp{"op": "write", "base": "state", "name": n, "text": "{}", "age": window + 1, "now": float64(lifecycleT0)})
	}

	for _, n := range live {
		ops = append(ops, lcOp{"op": "write", "base": "state", "name": n, "text": "{}", "age": window - 60, "now": float64(lifecycleT0)})
	}

	for _, n := range foreign {
		ops = append(ops, lcOp{"op": "write", "base": "state", "name": n, "text": "{}", "age": window * 10, "now": float64(lifecycleT0)})
	}

	ops = append(ops, half("h", environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600), lifecycleT0), lcOp{"op": "list", "base": "state"})
	left := strings.Join(anyStrings(w.last(ops...)), " ")

	for _, n := range stale {
		if strings.Contains(left, n) {
			t.Errorf("%s was not pruned: %s", n, left)
		}
	}

	for _, n := range append(live, foreign...) {
		if !strings.Contains(left, n) {
			t.Errorf("%s was pruned though it is recent or not the plugin's: %s", n, left)
		}
	}

	if !strings.Contains(left, "lifecycle-"+launchA+".json") {
		t.Errorf("the running container's own file is gone: %s", left)
	}
}

func TestTheDeadlineIsAnnouncedOnceAndNeverEndsTheSession(t *testing.T) {
	w := newLifecycleWorld(t)
	deadline := float64(lifecycleT0 + 2*3600)
	env := func(launch string, extra ...any) map[string]string {
		return environ(append([]any{"CCY_LIFECYCLE_DEADLINE_EPOCH", int(deadline), "CCY_LIFECYCLE_LAUNCH_ID", launch}, extra...)...)
	}

	out := w.run(half("h", env(launchA), lifecycleT0), idle("h", deadline-1), idle("h", deadline), idle("h", deadline+60),
		idle("h", deadline+3600), idle("h", deadline+86_400))
	w.expect("quiet until the deadline", "None", out[1])
	w.expect("notified at the deadline", "deadline-reached", out[2])

	for i := 3; i < 6; i++ {
		w.expect("told once, and the deadline never exits", "None", out[i])
	}

	out = w.run(half("h", env(launchA), lifecycleT0), idle("h", deadline), half("h", env(launchA), deadline+10), idle("h", deadline+20))
	w.expect("the notice is not repeated after a hot reload", "None", out[3])

	marker := fmt.Sprintf("deadline-%d-", int(deadline))
	out = w.run(half("h", env(launchA), lifecycleT0), idle("h", deadline), lcOp{"op": "list", "base": "state"},
		half("h", env(launchB), deadline+120), idle("h", deadline+180))
	w.expect("the notice is not repeated after a restart into a new container", "None", out[4])

	if !strings.Contains(strings.Join(anyStrings(out[2]), " "), marker) {
		t.Errorf("the announcement left no marker: %v", out[2])
	}

	maxEnv := func(launch string) map[string]string { return env(launch, "CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600) }
	out = w.run(half("h", maxEnv(launchA), lifecycleT0), idle("h", deadline), half("h", maxEnv(launchB), deadline+60),
		idle("h", deadline+61), idle("h", deadline+60+2*3600+60))
	w.expect("a relaunch after the notice is quiet", "None", out[3])
	w.expect("a relaunch after the notice does not restart for max age", "None", out[4])

	out = w.run(half("h", env(launchA), lifecycleT0), idleAs("h", deadline, nil), lcOp{"op": "list", "base": "state"},
		half("h", env(launchA), deadline+10), idleAs("h", deadline+20, nil))
	w.expect("with no single session id the notice is kept per container", "deadline-reached", out[1])
	w.expect("and is not repeated", "None", out[4])

	if got := strings.Join(anyStrings(out[2]), " "); got != "lifecycle-"+launchA+".json" {
		t.Errorf("only the container's own file is written: %s", got)
	}

	out = w.run(half("h", env(launchA), lifecycleT0), idle("h", deadline),
		half("later", environ("CCY_LIFECYCLE_DEADLINE_EPOCH", int(deadline)+3600), deadline+10),
		idle("later", deadline+3599), idle("later", deadline+3600))
	w.expect("a different deadline notifies again (before)", "None", out[3])
	w.expect("a different deadline notifies again", "deadline-reached", out[4])

	out = w.run(half("h", env(launchA), lifecycleT0), idle("h", deadline),
		readFile(fmt.Sprintf("deadline-%d-%s.json", int(deadline), sessionKey("sess-test"))))
	m := as[map[string]any](t, out[2])
	mText := as[string](t, m["text"])

	if m["mode"] != float64(0o600) || strings.Contains(mText, "sess-test") {
		t.Errorf("the session marker is private and holds no session id: %v", m)
	}
}

// sessionKey is the marker's name for a session: the first 32 hex characters of its SHA-256.
func sessionKey(session string) string {
	sum := sha256.Sum256([]byte(session))

	return hex.EncodeToString(sum[:])[:32]
}

func TestARestartIsNotAskedForOnceTheDeadlineWasAnnounced(t *testing.T) {
	w := newLifecycleWorld(t)
	deadline := lifecycleT0 + 3600
	env := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600, "CCY_LIFECYCLE_DEADLINE_EPOCH", deadline)

	out := w.run(half("h", env, lifecycleT0), idle("h", float64(deadline)), idle("h", lifecycleT0+2*3600+10))
	w.expect("the deadline is announced", "deadline-reached", out[1])
	w.expect("a session told to wrap up is not restarted", "None", out[2])

	far := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 2*3600, "CCY_LIFECYCLE_DEADLINE_EPOCH", lifecycleT0+10*86_400)
	w.expect("a far deadline leaves the restart", "exit", w.last(half("h", far, lifecycleT0), idle("h", lifecycleT0+2*3600)))
}

func TestAFirstJoinRelaunchRequestAsksForARestart(t *testing.T) {
	w := newLifecycleWorld(t)
	env := map[string]string{"PINGBUS_MEMBERSHIP": w.mnt}
	request := `{"v": 1, "generation": 2, "written_ms": 1}`

	out := w.run(half("h", env, lifecycleT0), idle("h", lifecycleT0), put("mount", "relaunch.json", request), idle("h", lifecycleT0))
	w.expect("no request, no restart", "None", out[1])
	w.expect("a request asks for a restart with no other feature", "exit", out[3])

	reason := as[string](t, as[map[string]any](t, out[3])["exit"])
	if !strings.Contains(reason, "team") || !strings.Contains(reason, "accept team messages") {
		t.Errorf("the reason says why: %q", reason)
	}

	out = w.run(half("h", env, lifecycleT0), put("mount", "relaunch.json", `{"v": 1, "generation": 2, "written_ms": 1, "why": "restart"}`), idle("h", lifecycleT0))
	reason = as[string](t, as[map[string]any](t, out[2])["exit"])

	if !strings.Contains(reason, "the owner restarted its team (ccy-teams restart)") || strings.Contains(reason, "accept team messages") {
		t.Errorf("a team restart request says the owner restarted the team: %q", reason)
	}

	out = w.run(half("h", env, lifecycleT0), put("mount", "relaunch.json", "{"), idle("h", lifecycleT0), lcOp{"op": "remove", "base": "mount", "name": "relaunch.json"},
		put("mount", "elsewhere.json", request), lcOp{"op": "symlink", "base": "mount", "name": "relaunch.json", "target": "elsewhere.json"}, idle("h", lifecycleT0))
	w.expect("a malformed request is not acted on", "None", out[2])
	w.expect("a linked request is not acted on", "None", out[6])

	// One byte over the limit still parses as JSON, so only the size check refuses it.
	head, tail := `{"v": 1, "pad": "`, `"}`
	big := head + strings.Repeat("x", 4097-len(head)-len(tail)) + tail
	out = w.run(half("h", env, lifecycleT0), put("mount", "relaunch.json", big), idle("h", lifecycleT0),
		lcOp{"op": "remove", "base": "mount", "name": "relaunch.json"}, put("mount", "relaunch.json", `{"v": 2}`), idle("h", lifecycleT0))
	w.expect("an oversized request is not acted on", "None", out[2])
	w.expect("a request of another version is not acted on", "None", out[5])
}

func TestWithoutAMembershipThereIsNothingToWatch(t *testing.T) {
	w := newLifecycleWorld(t)

	if err := rootfs.WriteFile(filepath.Join(w.mnt, "relaunch.json"), []byte(`{"v": 1, "generation": 2, "written_ms": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, env := range []map[string]string{{}, {"PINGBUS_MEMBERSHIP": "off"}, {"PINGBUS_MEMBERSHIP": "relative"}} {
		w.expect(fmt.Sprint(env), "None", w.last(half("h", env, lifecycleT0), idle("h", lifecycleT0)))
	}

	// A relative path is not a membership directory, even when it holds a request from the
	// directory the plugin happens to run in.
	out := w.run(lcOp{"op": "mkdir", "base": "state", "name": "rel"}, put("state", "rel/relaunch.json", `{"v": 1, "generation": 2, "written_ms": 1}`),
		half("h", map[string]string{"PINGBUS_MEMBERSHIP": "rel"}, lifecycleT0), idle("h", lifecycleT0))
	w.expect("a relative membership path is not watched", "None", out[3])

	mixed := environ("CCY_LIFECYCLE_MAX_AGE_SECONDS", 1800)
	mixed["PINGBUS_MEMBERSHIP"] = filepath.Join(w.mnt, "none")
	w.expect("the lifecycle features still work beside it", "exit", w.last(half("h", mixed, lifecycleT0), idle("h", lifecycleT0+1801)))
}
