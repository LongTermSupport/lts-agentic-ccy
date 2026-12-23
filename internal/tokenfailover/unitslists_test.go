package tokenfailover

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// serviceSettings reads the two lines of the service the lists file hangs on: the condition's
// path and the CCY_STATE_DIR the engine is started with. A specifier is %%, a quoted value is
// the one systemd reads.
func serviceSettings(t *testing.T, lists string) (condition, stateDir string) {
	t.Helper()

	for _, line := range strings.Split(unitTextFor(t, "ccy-token-failover.service", lists), "\n") {
		if v, ok := strings.CutPrefix(line, "ConditionPathExists="); ok {
			condition = strings.ReplaceAll(v, "%%", "%")
		}

		// The PATH line is fixed text, asserted with the service's other lines.
		if v, ok := strings.CutPrefix(line, "Environment="); ok && !strings.HasPrefix(v, "PATH=") {
			unquoted, err := strconv.Unquote(v)
			if err != nil {
				t.Fatalf("Environment value %s is not a quoted string: %v", v, err)
			}

			assign, found := strings.CutPrefix(strings.ReplaceAll(unquoted, "%%", "%"), "CCY_STATE_DIR=")
			if !found {
				t.Fatalf("Environment sets something else: %s", v)
			}

			stateDir = assign
		}
	}

	if condition == "" || stateDir == "" {
		t.Fatalf("the service names condition %q and state dir %q", condition, stateDir)
	}

	return condition, stateDir
}

func unitTextFor(t *testing.T, name, lists string) string {
	t.Helper()

	for _, u := range Units(lists) {
		if u.Name == name {
			return u.Text
		}
	}

	t.Fatalf("no unit named %q", name)

	return ""
}

// The unit's condition and the file the engine reads are one fact, so they cannot disagree
// whatever the state directory is: the process that installs resolves the path, and the engine is
// started with the directory that path sits in.
func TestTheConditionAndTheEngineNameTheSameFileWhateverTheStateDirectory(t *testing.T) {
	hosts := map[string]map[string]string{
		"the default state home":      {"HOME": "/home/owner"},
		"another XDG_STATE_HOME":      {"HOME": "/home/owner", "XDG_STATE_HOME": "/srv/state"},
		"an override":                 {"HOME": "/home/owner", "CCY_STATE_DIR": "/mnt/ccy-state"},
		"an override beating the XDG": {"HOME": "/home/owner", "XDG_STATE_HOME": "/srv/state", "CCY_STATE_DIR": "/mnt/ccy-state"},
		"a space in the path":         {"HOME": "/home/owner", "CCY_STATE_DIR": "/mnt/my state"},
		"a percent in the path":       {"HOME": "/home/owner", "CCY_STATE_DIR": "/mnt/100%/state"},
		"a quote in the path":         {"HOME": "/home/owner", "CCY_STATE_DIR": `/mnt/a"b/state`},
		"a backslash in the path":     {"HOME": "/home/owner", "CCY_STATE_DIR": `/mnt/a\b/state`},
	}

	for name, env := range hosts {
		t.Run(name, func(t *testing.T) {
			getenv := func(k string) string { return env[k] }

			sessions, err := registry.Dir(getenv)
			if err != nil {
				t.Fatal(err)
			}

			lists := ListsPath(sessions)
			condition, stateDir := serviceSettings(t, lists)

			// The engine runs with only what the unit gives it.
			engineSessions, err := registry.Dir(func(k string) string {
				if k == "CCY_STATE_DIR" {
					return stateDir
				}

				return ""
			})
			if err != nil {
				t.Fatal(err)
			}

			if got := ListsPath(engineSessions); got != condition || got != lists {
				t.Errorf("the engine reads %q, the condition checks %q, the installer resolved %q", got, condition, lists)
			}
		})
	}
}

// A path the unit cannot carry safely is refused before any unit is written.
func TestAListsPathThatCannotBeCarriedIsRefused(t *testing.T) {
	for name, lists := range map[string]string{
		"empty":             "",
		"relative":          "state/ccy/session-token-lists",
		"a newline":         "/srv/state\n/ccy/session-token-lists",
		"a carriage return": "/srv/state\r/ccy/session-token-lists",
		"a NUL":             "/srv/state\x00/ccy/session-token-lists",
		"a DEL":             "/srv/state\x7f/ccy/session-token-lists",
		"not the lists":     "/srv/state/ccy/elsewhere",
	} {
		t.Run(name, func(t *testing.T) {
			r := newInstallRig(t)
			r.in.Lists = lists

			if _, err := r.in.Enable(t.Context()); err == nil {
				t.Fatal("Enable accepted it")
			}

			if len(systemctlCalls(r.fake)) != 0 {
				t.Errorf("systemctl was called: %v", systemctlCalls(r.fake))
			}

			if _, err := rootfs.Stat(r.unit(ServiceName)); err == nil {
				t.Error("a unit was written")
			}
		})
	}
}

// A host whose state directory moved gets its unit rewritten, so the condition follows the
// engine instead of keeping the old path.
func TestEnableRewritesAUnitWhoseListsPathChanged(t *testing.T) {
	r := newInstallRig(t)

	if !r.enable(t) {
		t.Fatal("the first enable wrote nothing")
	}

	if r.enable(t) {
		t.Fatal("a second enable with the same path wrote something")
	}

	r.freshRunner()
	r.in.Lists = "/mnt/ccy-state/session-token-lists"

	if !r.enable(t) {
		t.Fatal("a moved state directory did not rewrite the unit")
	}

	got, err := rootfs.ReadFile(r.unit(ServiceName))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), "ConditionPathExists=/mnt/ccy-state/session-token-lists\n") ||
		strings.Contains(string(got), testLists) {
		t.Errorf("the unit still names the old file:\n%s", got)
	}

	calls := strings.Join(systemctlCalls(r.fake), "|")
	if !strings.Contains(calls, "daemon-reload") {
		t.Errorf("systemd was not reloaded: %s", calls)
	}
}

func TestTheUnitsNameTheFileAsTheInstallerGaveIt(t *testing.T) {
	r := newInstallRig(t)
	r.in.Lists = filepath.Join("/srv", "other", "ccy", listsFile)
	r.enable(t)

	got, err := rootfs.ReadFile(r.unit(ServiceName))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"ConditionPathExists=/srv/other/ccy/session-token-lists\n",
		"Environment=\"CCY_STATE_DIR=/srv/other/ccy\"\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the unit lacks %q:\n%s", want, got)
		}
	}
}

// systemd reads %x as a specifier in both lines, so a literal percent is written doubled, and the
// environment assignment is one quoted string with its quote and backslash escaped.
func TestThePathIsWrittenAsSystemdReadsIt(t *testing.T) {
	text := unitTextFor(t, "ccy-token-failover.service", `/mnt/100%/a "b"\c/ccy/session-token-lists`)

	for _, want := range []string{
		"ConditionPathExists=/mnt/100%%/a \"b\"\\c/ccy/session-token-lists\n",
		`Environment="CCY_STATE_DIR=/mnt/100%%/a \"b\"\\c/ccy"` + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the service lacks %q:\n%s", want, text)
		}
	}
}
