package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// Ports scripts/test-ccy-restore-askpass.bash, "the wiring": each piece the other tests drive alone
// is called where the production path runs, and in the order that keeps a passphrase from outliving
// the step that needed it. These are text checks of the launcher's and entrypoint's own lines, as
// the legacy suite's were: a line that stays but is dead, or moves into another branch, would not
// fail them. The behaviour each line serves is run by the other restore tests of this package,
// through the real libraries.

// lineNumber is the 1-based number of the first line of text that is exactly line, or 0.
func lineNumber(text, line string) int {
	for i, got := range strings.Split(text, "\n") {
		if got == line {
			return i + 1
		}
	}

	return 0
}

func requireLine(t *testing.T, text, line string) int {
	t.Helper()

	n := lineNumber(text, line)
	if n == 0 {
		t.Fatalf("no line reads exactly %q", line)
	}

	return n
}

func TestTheEntrypointAddsKeysThroughTheHelperAndFinishesBeforeClaudeStarts(t *testing.T) {
	t.Parallel()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	add := requireLine(t, entrypoint, `        if ! restore_askpass_ssh_add "$RESTORE_ASKPASS_MOUNT" "$key" 2>&1; then`)
	finish := requireLine(t, entrypoint, `restore_askpass_finish "$RESTORE_ASKPASS_MOUNT"`)
	start := requireLine(t, entrypoint, `exec /usr/local/bin/_ccy-start-claude "$@"`)

	if add >= finish || finish >= start {
		t.Errorf("the key loop is at line %d, the finish at %d, Claude's start at %d: want add < finish < start", add, finish, start)
	}
}

func TestTheLauncherTakesStagesAndHandsOnTheRestorePassphrase(t *testing.T) {
	t.Parallel()

	launcher := launcherText(t)

	// A restart of a restored session relaunches unattended too, so the file is taken on any
	// unattended launch: the marker starts as the restore flag.
	requireLine(t, launcher, `CCY_UNATTENDED_LAUNCH="$SESSION_RESTORE"`)
	requireLine(t, launcher, `ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`)
	requireLine(t, launcher, `    ccy_restore_askpass_container "$RESTORE_SSH_PASSPHRASE_FILE" || exit 1`)
	requireLine(t, launcher, `    "${SSH_RUN_OPTS[@]}" \`)
}

func TestTheLaunchersCleanupAndProbeGuardAreWhereTheyMustBe(t *testing.T) {
	t.Parallel()

	launcher := launcherText(t)
	cleanup := between(t, launcher, "\ncleanup() {", "\n}\n")

	for _, want := range []string{
		"CCY_RESTORE_ASKPASS_DIR",
		"\n    _probe_agent_stop\n",
		"\n    ccy_askpass_passphrase_discard\n",
		"\n    ccy_agent_filter_stop\n",
	} {
		if !strings.Contains(cleanup, want) {
			t.Errorf("the launcher's cleanup does not hold %q", strings.TrimSpace(want))
		}
	}

	// The guard is set before the probe runs, because the cleanup trap that replaces it comes
	// later; the one-key agent starts under that guard and before the probe signs through it.
	guard := requireLine(t, launcher, `trap '_probe_agent_stop; ccy_askpass_passphrase_discard; ccy_agent_filter_stop' EXIT`)
	filter := requireLine(t, launcher, `ccy_agent_filter_start || exit 1`)
	probe := requireLine(t, launcher, `build_ssh_mounts_and_validate "ccy" || exit 1`)

	if guard >= filter || filter >= probe {
		t.Errorf("the guard is at line %d, the one-key agent starts at %d, the probe at %d: want guard < agent < probe", guard, filter, probe)
	}
}
