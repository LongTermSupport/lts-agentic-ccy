package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// busStub replaces exec, which a function of that name takes precedence over, so the entrypoint's
// last line prints what the session would get instead of replacing the shell. The variables are read
// in a child, so only exported values count, as they would for the session.
const busStub = `exec() {
    local IFS='|'
    printf 'argv=%s\n' "$*"
    printf 'teamchat=%s\n' "$(bash -c 'printf %s "${TEAMCHAT_MEMBERSHIP-unset}"')"
    printf 'wrapper=%s\n' "$(bash -c 'printf %s "${CCY_CLAUDE_WRAPPER-unset}"')"
    builtin exit 0
}
`

// busResult is what the step did: how it ended, and the lines of the stub it reached, by name.
type busResult struct {
	code   int
	stderr string
	seen   map[string]string
}

// busRun is the entrypoint's project env step and its agent team bus tail, cut out of the real file
// and pointed at a throwaway workspace in place of /workspace, run under set -e as the entrypoint
// runs them with the launcher's variables (exported first, as docker -e would) and args as the
// session's command.
func busRun(t *testing.T, ccyEnv, ccyEnvLocal string, launcher []string, args ...string) busResult {
	t.Helper()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))
	project := between(t, entrypoint, "# >>> PROJECT-ENV\n", "# <<< PROJECT-ENV\n")

	_, tail, found := strings.Cut(entrypoint, "# >>> AGENT-BUS\n")
	if !found {
		t.Fatal("entrypoint.sh has no AGENT-BUS block")
	}

	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".claude", "ccy"), 0o750); err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string]string{"ccy.env": ccyEnv, "ccy.env.local": ccyEnvLocal} {
		if content == "" {
			continue
		}

		if err := rootfs.WriteFile(filepath.Join(ws, ".claude", "ccy", name), []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// The test's own bus variables must not leak in: the launcher's are the ones exported below.
	script := "unset \"${!PINGBUS_@}\" \"${!TEAMCHAT_@}\" CCY_CLAUDE_WRAPPER\n" +
		"export " + strings.Join(append([]string{"CCY_UNUSED=1"}, launcher...), " ") + "\n" + busStub + "set -e\n" +
		strings.ReplaceAll(project, "/workspace", ws) + "# >>> AGENT-BUS\n" + tail

	got := runBash(t, script, args...)
	res := busResult{code: got.code, stderr: got.stderr, seen: map[string]string{}}

	for _, line := range strings.Split(got.stdout, "\n") {
		if name, value, ok := strings.Cut(line, "="); ok && regexp.MustCompile(`^[a-z]+$`).MatchString(name) {
			res.seen[name] = value
		}
	}

	return res
}

const startClaude = "/usr/local/bin/_ccy-start-claude"

// With no project file, the session's command goes to ccy-start-claude untouched, and the launcher's
// variables reach it.
func TestTheAgentBusStepHandsTheCommandToStartClaudeUntouched(t *testing.T) {
	t.Parallel()

	got := busRun(t, "", "", nil, "claude", "--dangerously-skip-permissions")

	if got.code != 0 || got.seen["argv"] != startClaude+"|claude|--dangerously-skip-permissions" {
		t.Fatalf("exit %d (%s), argv %q: the command must reach ccy-start-claude as it was", got.code, got.stderr, got.seen["argv"])
	}

	if got.seen["teamchat"] != "unset" {
		t.Errorf("teamchat %q, want it unset where the launcher passed none", got.seen["teamchat"])
	}

	got = busRun(t, "", "", []string{"TEAMCHAT_MEMBERSHIP=/run/teamchat/membership"}, "claude")
	if got.code != 0 || got.seen["teamchat"] != "/run/teamchat/membership" {
		t.Fatalf("exit %d, teamchat %q: the launcher's membership must reach the session", got.code, got.seen["teamchat"])
	}
}

// A wrapper ccy.env sets without export still reaches ccy-start-claude: the entrypoint exports it.
func TestAWrapperCcyEnvSetsWithoutExportReachesTheSession(t *testing.T) {
	t.Parallel()

	got := busRun(t, `CCY_CLAUDE_WRAPPER="python3 /x.py --"`, "", nil, "claude")

	if got.code != 0 || got.seen["wrapper"] != "python3 /x.py --" {
		t.Fatalf("exit %d (%s), wrapper %q", got.code, got.stderr, got.seen["wrapper"])
	}
}

// The seats of a session come only from the host: a launch in which ccy.env or ccy.env.local sets,
// changes or unsets a TEAMCHAT_ variable is refused, naming the variables. The v1 variables are no
// longer this step's: ccy-start-claude refuses every v1 launch.
func TestAProjectFileThatTouchesATeamchatVariableRefusesTheLaunch(t *testing.T) {
	t.Parallel()

	membership := "TEAMCHAT_MEMBERSHIP=/run/teamchat/membership"

	for name, c := range map[string]struct {
		env, local string
		launcher   []string
		named      []string
	}{
		"set by the untracked local file": {
			"", "export TEAMCHAT_MEMBERSHIP=/run/teamchat/membership", nil,
			[]string{"TEAMCHAT_MEMBERSHIP"},
		},
		"unset by the tracked file":    {"unset TEAMCHAT_MEMBERSHIP", "", []string{membership}, []string{"TEAMCHAT_MEMBERSHIP"}},
		"changed by the local file":    {"", "export TEAMCHAT_X=2", []string{"TEAMCHAT_X=1"}, []string{"TEAMCHAT_X"}},
		"two names, each named once":   {"export TEAMCHAT_B=2", "export TEAMCHAT_A=2", []string{"TEAMCHAT_A=1", "TEAMCHAT_B=1"}, []string{"TEAMCHAT_A", "TEAMCHAT_B"}},
		"a name changed in both files": {"export TEAMCHAT_X=2", "export TEAMCHAT_X=3", []string{"TEAMCHAT_X=1"}, []string{"TEAMCHAT_X"}},
	} {
		got := busRun(t, c.env, c.local, c.launcher, "claude")

		if got.code != 1 {
			t.Errorf("%s: exit %d, want 1 (the launch is refused)", name, got.code)
		}

		if _, reached := got.seen["argv"]; reached {
			t.Errorf("%s: ccy-start-claude was reached after the refusal", name)
		}

		want := "sets, changes or unsets " + strings.Join(c.named, " ") + "."
		if !strings.Contains(got.stderr, want) || !strings.Contains(got.stderr, "Take every TEAMCHAT_* line out of the file.") {
			t.Errorf("%s: stderr %q, want it to say %q and what to do", name, got.stderr, want)
		}
	}
}

// A file that leaves every TEAMCHAT_ variable as it was, even by setting one to its own value, is no
// refusal; and a v1 variable it sets is left to ccy-start-claude.
func TestAProjectFileThatLeavesTheTeamchatVariablesAloneIsNoRefusal(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		env      string
		launcher []string
	}{
		"a name set to its own value": {"export TEAMCHAT_X=1", []string{"TEAMCHAT_X=1"}},
		"a v1 name set":               {"export PINGBUS_SEATS=dev1@team-a", nil},
		"a v1 name unset":             {"unset PINGBUS_MEMBERSHIP", nil},
	} {
		got := busRun(t, c.env, "", c.launcher, "claude")

		if got.code != 0 || got.seen["argv"] != startClaude+"|claude" {
			t.Errorf("%s: exit %d (%s), argv %q, want the launch to go on", name, got.code, got.stderr, got.seen["argv"])
		}
	}
}

// The image and the start command carry no v1 kit: the builder builds none, the image links none, the
// build fails if its context still holds one, and ccy-start-claude names no path of it.
func TestTheImageAndTheStartCommandCarryNoV1Kit(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	start := fileText(t, filepath.Join(modroot.Dir(t), "internal", "ccystart", "ccystart.go"))

	for name, c := range map[string]struct {
		text, pattern string
		present       bool
	}{
		"the builder builds no v1 program": {dockerfile, `helpers\.pingbus\.bundle|cmd/pingbus-status-line|/out/optional/agent-bus`, false},
		"the image links no v1 program":    {dockerfile, `/usr/local/bin/pingbus`, false},
		"the build fails on a context that still holds the kit": {
			dockerfile,
			`if \[ -e /opt/claude-yolo/optional/agent-bus \]; then`, true,
		},
		"the image copies the builder's optional over the context's": {
			dockerfile,
			`(?m)^COPY --from=ccy-builder /out/optional/ /opt/claude-yolo/optional/$`, true,
		},
		"ccy-start-claude carries no v1 kit path": {start, `optional/agent-bus|pingbus-home|/usr/local/bin/pingbus`, false},
	} {
		if found := regexp.MustCompile(c.pattern).MatchString(c.text); found != c.present {
			t.Errorf("%s: found %v, want %v", name, found, c.present)
		}
	}
}
