package ccylaunch

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A restore or a restart that starts no session exits non-zero, which is what keeps a restored
// session's record.

// cancelStatusLines are the launcher's own lines that settle what a cancelled launch exits with.
func cancelStatusLines(launcher string) string {
	var out strings.Builder

	for _, line := range strings.Split(launcher, "\n") {
		if strings.HasPrefix(line, "CCY_CANCEL_STATUS=") || strings.HasSuffix(line, " || CCY_CANCEL_STATUS=1") {
			out.WriteString(line + "\n")
		}
	}

	return out.String()
}

func TestARestoredLaunchThatStartsNoSessionExitsNonZero(t *testing.T) {
	t.Parallel()

	settle := cancelStatusLines(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")))
	tokenExit := launcherBlock(t, "post_create_token_exit() {", "}")
	menuExit := launcherBlock(t, "ccy_container_menu_exit() {", "}")

	for _, launch := range []struct {
		name, env string
		want      int
	}{
		{"by hand", "CCY_SESSION_RESTORE= CCY_RESTART_RELAUNCH_SESSION=", 0},
		{"a restore", "CCY_SESSION_RESTORE=1 CCY_RESTART_RELAUNCH_SESSION=", 1},
		{"a restart", "CCY_SESSION_RESTORE= CCY_RESTART_RELAUNCH_SESSION=session-1", 1},
	} {
		for _, way := range []struct{ name, script string }{
			{"a token made instead of a launch", tokenExit + "CREATED_TOKEN_FILE=made\npost_create_token_exit\n"},
			{"a container menu answered q", menuExit + "ccy_container_menu_exit 1\n"},
		} {
			t.Run(launch.name+": "+way.name, func(t *testing.T) {
				t.Parallel()

				res := runBash(t, "set -e\nexport "+launch.env+"\n"+settle+way.script)
				if res.code != launch.want {
					t.Errorf("exit %d, want %d: %s%s", res.code, launch.want, res.stdout, res.stderr)
				}
			})
		}
	}
}

// oneShotExits are the launcher's commands that finish their own work and are never a session,
// each by the two lines before its exit.
var oneShotExits = []string{
	`printf 'ccy version %s\nHash: %s\n' "$CCY_VERSION" "$CCY_HASH"`,
	`case "${image_said,,}" in *"image not known"* | *"no such"*) ;; *) echo "($CONTAINER_ENGINE could not say: $image_said)" ;; esac | fi`,
	`show_container_top "yolo"`,
	`list_tokens "$TOKEN_DIR" "ccy"`,
	`create_dockerfile_guided "$CCY_LAUNCHER_PATH" "ccy"`,
	`echo "  rm .claude/ccy/allowed-hostnames" | fi`,
	`custom_dockerfile "$CCY_LAUNCHER_PATH" "ccy"`,
}

// zeroExit is an exit the launcher script writes with status 0 or with none.
var zeroExit = regexp.MustCompile(`(^|[;&|{]\s*|\b(then|else|do)\s+|\)\s+)exit(\s+["']?0["']?)?\s*($|[;#}])`)

func TestZeroExitReadsTheUsualSpellings(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"exit 0", "exit", `exit "0"`, "exit 0 ;;", "exit 0 # done", "then exit 0; fi", "{ exit 0; }",
		"a && exit 0", "a || exit", "n) exit 0 ;;",
	} {
		if !zeroExit.MatchString(line) {
			t.Errorf("%q is not read as an exit with status 0", line)
		}
	}

	for _, line := range []string{
		"exit 1", `exit "$CCY_CANCEL_STATUS"`, "exit $?", `echo "Press exit to leave"`, "exit 10",
	} {
		if zeroExit.MatchString(line) {
			t.Errorf("%q is read as an exit with status 0", line)
		}
	}
}

// The launcher script's own exits with status 0 are its one-shot commands'.
func TestTheLauncherScriptWritesExitZeroOnlyForAOneShotCommand(t *testing.T) {
	t.Parallel()

	var before []string

	for i, line := range strings.Split(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if zeroExit.MatchString(line) {
			prev := before[len(before)-1]
			both := before[len(before)-2] + " | " + prev

			if !slices.Contains(oneShotExits, prev) && !slices.Contains(oneShotExits, both) {
				t.Errorf("line %d: %q ends the launch with status 0 after %q: a cancelled launch exits \"$CCY_CANCEL_STATUS\"", i+1, line, both)
			}
		}

		before = append(before, line)
	}
}
