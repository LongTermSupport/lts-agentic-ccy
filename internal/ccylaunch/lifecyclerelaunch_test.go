package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// relaunchDriver asks the lifecycle plugin what it does at an idle tick when the membership
// directory is argv[2], with the plugin's own file as argv[1]. It writes no bytecode: the plugin is
// loaded from the source tree, and a __pycache__ there would ship in the release.
const relaunchDriver = `cd "${3:-.}" || exit 97
exec python3 -B -I - "$@" <<'PY'
import importlib.util, os, sys

spec = importlib.util.spec_from_file_location("ccy_lifecycle", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
sys.modules["ccy_lifecycle"] = mod
spec.loader.exec_module(mod)


class Api:
    def __init__(self):
        self.audits = []

    def audit(self, message):
        self.audits.append(message)

    def ExitForRestart(self, reason):
        return ("exit", reason)


api = Api()
environ = {} if sys.argv[2] == "-" else {mod.ENV_MEMBERSHIP: sys.argv[2]}
def open_descriptors():
    count = 0
    for number in range(256):
        try:
            os.fstat(number)
        except OSError:
            continue
        count += 1
    return count


half = mod.LifecycleHalf(api, environ)
print("RESULT=%r" % (half.on_idle(None),))
before = open_descriptors()
for _ in range(25):
    half.on_idle(None)
print("LEAKED=%d" % (open_descriptors() - before))
print("AUDITS=%d" % len(api.audits))
PY
`

const (
	joinReason    = "joined a team: relaunching once to accept team messages"
	restartReason = "the owner restarted its team (ccy-teams restart): relaunching to resume"
)

// What the supervisor does about a request in the membership directory is decided by what the
// request IS: only a regular file holding a version 1 object counts, and anything else is no
// request at all, never a crash of the supervisor's idle tick.
func TestTheLifecyclePluginIgnoresAnythingButARegularRelaunchRequest(t *testing.T) {
	t.Parallel()

	plugin := filepath.Join(launcherDir(t), "supervisor-plugins", "ccy_lifecycle.py")

	if _, err := os.Stat(plugin); err != nil {
		t.Fatal(err)
	}

	// Valid JSON with trailing space, so only the size check can refuse it.
	pad := strings.Repeat(" ", 5000)

	for name, c := range map[string]struct {
		kind  string // what relaunch.json is; the body is written when it is a file
		body  string
		want  string
		audit string
	}{
		"no file":             {"none", "", "None", "0"},
		"a version 1 request": {"file", `{"v":1}`, "('exit', '" + joinReason + "')", "1"},
		"a restart request":   {"file", `{"v":1,"why":"restart"}`, "('exit', '" + restartReason + "')", "1"},
		"a directory of that name": {
			"dir", "", "None", "0",
		},
		"a directory of that name holding a request": {
			"dir-with-request", `{"v":1}`, "None", "0",
		},
		"a symlink to a valid request": {"symlink", `{"v":1}`, "None", "0"},
		"a named pipe":                 {"fifo", "", "None", "0"},
		"not JSON":                     {"file", "{not json", "None", "0"},
		"a JSON list":                  {"file", `[{"v":1}]`, "None", "0"},
		"another version":              {"file", `{"v":2}`, "None", "0"},
		"over the size limit":          {"file", `{"v":1}` + pad, "None", "0"},
	} {
		dir := t.TempDir()
		makeRelaunch(t, dir, c.kind, c.body)

		got := runBash(t, relaunchDriver, plugin, dir)
		if got.code != 0 {
			t.Errorf("%s: the plugin failed (code %d): %s", name, got.code, lastLines(got.stderr))

			continue
		}

		if !strings.Contains(got.stdout, "RESULT="+c.want+"\n") || !strings.Contains(got.stdout, "AUDITS="+c.audit+"\n") {
			t.Errorf("%s: %q, want result %s and %s audit lines", name, got.stdout, c.want, c.audit)
		}

		if !strings.Contains(got.stdout, "LEAKED=0\n") {
			t.Errorf("%s: the plugin leaks descriptors across idle ticks: %q", name, got.stdout)
		}
	}
}

func TestTheLifecyclePluginAsksNothingOfAMissingMembershipDirectory(t *testing.T) {
	t.Parallel()

	plugin := filepath.Join(launcherDir(t), "supervisor-plugins", "ccy_lifecycle.py")

	// A relative path would be read from wherever the supervisor happens to run, so even a real
	// request there is no request.
	here := t.TempDir()
	if err := os.Mkdir(filepath.Join(here, "member"), 0o700); err != nil {
		t.Fatal(err)
	}

	writeRelaunch(t, filepath.Join(here, "member"), `{"v":1}`)

	for name, dir := range map[string]string{"unset": "-", "relative": "member"} {
		got := runBash(t, relaunchDriver, plugin, dir, here)
		if got.code != 0 || !strings.Contains(got.stdout, "RESULT=None\n") {
			t.Errorf("%s: code %d, %q: %s", name, got.code, got.stdout, lastLines(got.stderr))
		}
	}
}

func writeRelaunch(t *testing.T, dir, body string) {
	t.Helper()

	if err := rootfs.WriteFile(filepath.Join(dir, "relaunch.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// makeRelaunch makes relaunch.json in dir the named kind of thing.
func makeRelaunch(t *testing.T, dir, kind, body string) {
	t.Helper()

	path := filepath.Join(dir, "relaunch.json")

	switch kind {
	case "none":
	case "file":
		writeRelaunch(t, dir, body)
	case "dir", "dir-with-request":
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}

		if kind == "dir-with-request" {
			writeRelaunch(t, path, body)
		}
	case "symlink":
		if err := rootfs.WriteFile(filepath.Join(dir, "real.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Symlink(filepath.Join(dir, "real.json"), path); err != nil {
			t.Fatal(err)
		}
	case "fifo":
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown kind %q", kind)
	}
}

// lastLines is the end of a traceback, where the exception is.
func lastLines(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}

	return strings.Join(lines, " | ")
}
