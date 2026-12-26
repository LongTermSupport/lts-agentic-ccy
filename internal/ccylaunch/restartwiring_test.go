package ccylaunch

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// The parser and its defaults are lifted out of the launcher and fed the argv a relaunch is given;
// then the first `if` of each prompt gate, lifted the same way, says whether the relaunch would
// enter that prompt. A relaunch has nobody to ask, so it must enter none.
var promptGates = []struct{ name, start string }{
	{"quick-launch", `if [[ "$NO_SSH_MODE" = false ]] && [[ ${#SSH_KEYS[@]} -eq 0 ]] && \`},
	{"key-picker", `if [ "$NO_SSH_MODE" = false ] && [ ${#SSH_KEYS[@]} -eq 0 ]; then`},
	{"token-flag", `if [ -n "$SPECIFIED_TOKEN" ]; then`},
	{"network-flag", `if [[ -n "$SPECIFIED_NETWORK" ]]; then`},
}

// gateText is the gate's `if` from its first line to the line ending in " then".
func gateText(launcher, start string) string {
	lines := strings.Split(launcher, "\n")

	for i, l := range lines {
		if l != start {
			continue
		}

		for j := i; j < len(lines); j++ {
			if strings.HasSuffix(lines[j], " then") {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
	}

	return ""
}

func TestARelaunchMeetsNoPromptInTheLaunchersOwnParserAndGates(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	parser := regexp.MustCompile(`(?ms)^FORCE_REBUILD=false\n.*?^done\n`).FindString(launcher)
	if !strings.Contains(parser, "for arg in \"$@\"; do\n") {
		t.Fatal("the launcher's argument parser was not found")
	}

	script := "print_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\n" + parser

	for _, g := range promptGates {
		found := gateText(launcher, g.start)
		if found == "" {
			t.Fatalf("the %s gate was not found in the launcher", g.name)
		}

		script += found + "\n    echo " + g.name + "=enters\nelse\n    echo " + g.name + "=skips\nfi\n"
	}

	file := filepath.Join(root, "gates.bash")
	if err := rootfs.WriteFile(file, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	gates := func(args ...string) string {
		ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
		defer cancel()

		var out, errOut bytes.Buffer

		cmd := exec.CommandContext(ctx, "bash", append([]string{file}, args...)...)
		cmd.Stdout, cmd.Stderr = &out, &errOut

		if err := cmd.Run(); err != nil {
			t.Fatalf("the gates did not run: %v\n%s", err, errOut.String())
		}

		return strings.Join(strings.Fields(out.String()), " ")
	}

	token := filepath.Join(root, "work.2027-01-01.token")
	key := filepath.Join(root, "key")

	if err := rootfs.WriteFile(key, []byte("placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	asked := []string{"--token", token, "--ssh-key", key, "--github-443", "--network", "proj-net", "--max-age", "3d", "--resume", restartSID}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"an ordinary launch with no flags meets every prompt (the gates are live)": {nil, "quick-launch=enters key-picker=enters token-flag=skips network-flag=skips"},
		"the relaunch of an all-prompts launch meets none":                         {asked, "quick-launch=skips key-picker=skips token-flag=enters network-flag=enters"},
		"a relaunch with no keys and no project network meets none of the pickers": {[]string{"--token", token, "--no-ssh", "--resume", restartSID}, "quick-launch=skips key-picker=skips token-flag=enters network-flag=skips"},
	} {
		if got := gates(tc.args...); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func lineNumbers(text string, match func(string) bool) []int {
	var found []int

	for i, l := range strings.Split(text, "\n") {
		if match(l) {
			found = append(found, i+1)
		}
	}

	return found
}

func exactLine(want string) func(string) bool { return func(l string) bool { return l == want } }

func containing(sub string) func(string) bool {
	return func(l string) bool { return strings.Contains(l, sub) }
}

func TestTheLauncherWiresTheRestartLibraryWhereARestartRuns(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	count := func(match func(string) bool) int { return len(lineNumbers(launcher, match)) }

	once := map[string]int{
		`source "$SCRIPT_DIR/lib/restart-request.bash"`: count(containing(`source "$SCRIPT_DIR/lib/restart-request.bash"`)),
		"container_rc=$?": count(containing("container_rc=$?")),
		`"$SCRIPT_DIR/claude-yolo" --checkout-file "$PWD" remove .claude/ccy/state/restart-request.json || exit 1`: count(exactLine(`"$SCRIPT_DIR/claude-yolo" --checkout-file "$PWD" remove .claude/ccy/state/restart-request.json || exit 1`)),
		`CCY_RESTART_HISTORY_DIR="$HOME/.cache/claude-yolo-restart-history"`:                                       count(exactLine(`CCY_RESTART_HISTORY_DIR="$HOME/.cache/claude-yolo-restart-history"`)),
		`ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`:                                           count(exactLine(`ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`)),
		`CCY_NO_CONTAINER_PROMPTS="$CCY_UNATTENDED_LAUNCH"`:                                                        count(exactLine(`CCY_NO_CONTAINER_PROMPTS="$CCY_UNATTENDED_LAUNCH"`)),
		`check_zombie_containers_startup "yolo" "$CCY_NO_CONTAINER_PROMPTS"`:                                       count(containing(`check_zombie_containers_startup "yolo" "$CCY_NO_CONTAINER_PROMPTS"`)),
		`check_project_containers_startup "$PROJECT_NAME" "yolo" "$CCY_NO_CONTAINER_PROMPTS"`:                      count(containing(`check_project_containers_startup "$PROJECT_NAME" "yolo" "$CCY_NO_CONTAINER_PROMPTS"`)),
		`|| check_and_start_compose_services "$SPECIFIED_NETWORK" "$PROJECT_NAME"; then`:                           count(containing(`|| check_and_start_compose_services "$SPECIFIED_NETWORK" "$PROJECT_NAME"; then`)),
		`if [ -d ".claude/ccy/sessions" ] && [ -z "$CCY_RESTART_RELAUNCH_SESSION" ]; then`:                         count(containing(`if [ -d ".claude/ccy/sessions" ] && [ -z "$CCY_RESTART_RELAUNCH_SESSION" ]; then`)),
	}

	for what, n := range once {
		if n != 1 {
			t.Errorf("the launcher holds %q %d times, want once", what, n)
		}
	}

	if n := len(regexp.MustCompile(`(?m)^CCY_LIBS=\(.* restart-request( |\))`).FindAllString(launcher, -1)); n != 1 {
		t.Errorf("the launcher lists the library in CCY_LIBS %d times, want once", n)
	}

	if n := strings.Count(launcher, `rm -rf "$CCY_RESTART_HISTORY_DIR"`); n != 0 {
		t.Errorf("a rebuild deletes the restart history %d times, want never", n)
	}

	if n := len(regexp.MustCompile(`(?m)ccy_unattended_stop (ssh-passphrase-needed "an SSH key needs|token-expired \\$|token-invalid \\$)`).FindAllString(launcher, -1)); n != 3 {
		t.Errorf("keys, an expired token and a failed token refuse a restart rather than ask in %d places, want 3", n)
	}

	if fn := regexp.MustCompile(`(?ms)^ccy_handle_restart_exit\(\) \{\n.*?^\}\n`).FindString(launcher); strings.Contains(fn, "VERSION_CHECK_CACHE/restart-history") {
		t.Error("the handler keeps restart history in the update-check cache, which a rebuild clears")
	}
}

// Every prompt the launcher itself holds on the launch path must fall where a restart's stdin is
// /dev/null: after the restart mark is read and before the terminal is handed back, which is before
// the container runs. The libraries' prompts are reached only through launcher calls inside that
// window, so the closed stdin covers them too.
func TestEveryLaunchPathPromptFallsInsideTheClosedStdinWindow(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	marker := lineNumbers(launcher, exactLine("ccy_restart_marker_take || exit 1"))
	restore := lineNumbers(launcher, containing(`exec <&"$CCY_RESTART_TTY_FD"`))
	run := lineNumbers(launcher, containing(`CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_TOKEN" ccy_agent_container run $DOCKER_FLAGS --rm`))
	save := lineNumbers(launcher, containing(`exec {CCY_RESTART_TTY_FD}<&0 </dev/null`))
	closeFD := lineNumbers(launcher, containing(`exec {CCY_RESTART_TTY_FD}<&-`))

	for what, lines := range map[string][]int{"the restart mark read": marker, "stdin handed back": restore, "the container run": run, "stdin saved and closed": save, "the saved descriptor closed": closeFD} {
		if len(lines) != 1 {
			t.Fatalf("%s is at %d places in the launcher, want one: %v", what, len(lines), lines)
		}
	}

	if marker[0] >= save[0] || save[0] >= restore[0] || restore[0] >= run[0] {
		t.Errorf("the order must be mark %d, close stdin %d, hand it back %d, run %d", marker[0], save[0], restore[0], run[0])
	}

	prompts := lineNumbers(launcher, func(l string) bool { return regexp.MustCompile(`read -r?p `).MatchString(l) })
	inside := 0

	for _, line := range prompts {
		if line >= run[0] {
			continue
		}

		inside++

		if line <= marker[0] || line >= restore[0] {
			t.Errorf("a prompt at launcher line %d falls outside the closed-stdin window (%d to %d)", line, marker[0], restore[0])
		}
	}

	if inside == 0 {
		t.Error("no launch-path prompt was found: the scan is broken, not the launcher clean")
	}
}

func TestTheNetworkChainHasARestartBranchBetweenNoNetworkAndDetection(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	noNetwork := lineNumbers(launcher, exactLine(`elif [[ "$NO_NETWORK_MODE" = true ]]; then`))
	restart := lineNumbers(launcher, exactLine(`elif [[ -n "$CCY_RESTART_RELAUNCH_SESSION" || "${CCY_NO_PROJECT_NETWORK:-}" = true ]]; then`))
	detect := lineNumbers(launcher, containing("# No network flags - check for persisted network preference first"))

	if len(noNetwork) == 0 || len(restart) == 0 || len(detect) == 0 {
		t.Fatalf("the network chain's branches were not found: %v %v %v", noNetwork, restart, detect)
	}

	if noNetwork[len(noNetwork)-1] >= restart[0] || restart[0] >= detect[0] {
		t.Errorf("the restart branch (line %d) must sit between --no-network (%v) and detection (%d)", restart[0], noNetwork, detect[0])
	}
}

func TestTheImageTurnsTheAgentViewOffAndLeavesBackgroundTasksOn(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	if n := len(lineNumbers(dockerfile, exactLine("ENV CLAUDE_CODE_DISABLE_AGENT_VIEW=1"))); n != 1 {
		t.Errorf("the image sets CLAUDE_CODE_DISABLE_AGENT_VIEW=1 %d times, want once", n)
	}

	if regexp.MustCompile(`CLAUDE_CODE_DISABLE_BACKGROUND_TASKS|disableBackgroundTasks`).MatchString(dockerfile) {
		t.Error("the image switches background tasks off")
	}
}
