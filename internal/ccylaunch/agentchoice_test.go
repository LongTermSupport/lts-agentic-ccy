package ccylaunch

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// The launcher's parse state at its defaults, the libraries loaded anew, and CCY_ROOT and a scratch
// directory for the script's own files ($4, as $OUT) given. No provider key is set in the shell.
const agentPrelude = `source "$1" || exit 90
source "$2" || exit 90
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
CLAUDE_ARGS=() CLAUDE_CMD_ARGS=() PROMPT_TEXT="" HEADLESS_MODE=false SUPERVISE_MODE=false
NO_SUPERVISE_MODE=false NO_BUS_MODE=false TEAMS_GIVEN=false OPT_MAX_AGE="" OPT_RUN_FOR=""
OPT_UNTIL="" CLAUDE_ARGS_BEFORE_SEPARATOR=""
unset CCY_MAX_AGE ANTHROPIC_API_KEY OPENROUTER_API_KEY
CCY_ROOT=$3
OUT=$4
shift 4
`

const agentRule = "════════════════════════════════════════════════════════════════════════════════"

// agentWorld is the two libraries, a CCY_ROOT with its provider-keys directory, and a directory for
// what a script writes.
type agentWorld struct {
	t           *testing.T
	lib, policy string
	root, out   string
	keysDir     string
}

func newAgentWorld(t *testing.T) *agentWorld {
	t.Helper()

	dir := t.TempDir()
	w := &agentWorld{
		t: t, lib: filepath.Join(launcherDir(t), "lib", "agent-choice.bash"),
		policy: filepath.Join(launcherDir(t), "lib", "network-policy.bash"),
		root:   filepath.Join(dir, "ccy"), out: filepath.Join(dir, "out"),
	}
	w.keysDir = filepath.Join(w.root, "provider-keys")

	// The libraries are read here too, so the test cache sees them as inputs: bash is a program the
	// cache cannot follow, and a change to a library must not replay a stale pass.
	for _, lib := range []string{w.lib, w.policy} {
		if fileText(t, lib) == "" {
			t.Fatalf("%s is empty", lib)
		}
	}

	for _, d := range []string{w.keysDir, w.out} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// key writes a provider key file with exactly this content and mode.
func (w *agentWorld) key(name, content string, mode fs.FileMode) {
	w.t.Helper()

	path := filepath.Join(w.keysDir, name)
	if err := rootfs.WriteFile(path, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}

	if err := rootfs.Chmod(path, mode); err != nil {
		w.t.Fatal(err)
	}
}

// run runs the body after the prelude, with args as the body's $1 and up.
func (w *agentWorld) run(body string, args ...string) bashResult {
	w.t.Helper()

	return runBash(w.t, agentPrelude+body, append([]string{w.lib, w.policy, w.root, w.out}, args...)...)
}

// outText is a file the script wrote into its scratch directory.
func (w *agentWorld) outText(name string) string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(w.out, name))
	if err != nil {
		w.t.Fatal(err)
	}

	return string(raw)
}

func checkAgentEqual(t *testing.T, label, got, want string) {
	t.Helper()

	if got != want {
		t.Errorf("%s: got %q, want %q", label, got, want)
	}
}

func checkAgentContains(t *testing.T, label, text, want string) {
	t.Helper()

	if !strings.Contains(text, want) {
		t.Errorf("%s: %q does not contain %q", label, text, want)
	}
}

// Either spelling chooses opencode and is not passed on; any other argument, near spellings
// included, is claude's own, in order.
func TestEitherSpellingChoosesOpencodeAndTheOtherArgumentsAreClaudes(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)

	for _, c := range []struct {
		label, agent, rest string
		args               []string
	}{
		{"-oc", "opencode", "--model|haiku|fix it", []string{"--model", "haiku", "-oc", "fix it"}},
		{"--opencode", "opencode", "", []string{"--opencode"}},
		{"near spellings", "claude", "--resume|-o|-c|--opencodes", []string{"--resume", "-o", "-c", "--opencodes"}},
	} {
		got := w.run("for a in \"$@\"; do ccy_agent_arg \"$a\"; done\nprintf '%s\\n%s' \"$CCY_AGENT\" \"$(IFS='|'; echo \"${CLAUDE_ARGS[*]}\")\"\n", c.args...)
		checkAgentEqual(t, c.label, got.stdout, c.agent+"\n"+c.rest)
	}
}

// A claude launch is left alone: no bus, supervisor or flag-check change, no container arguments, the
// launcher's banner byte for byte and its command with every argument kept.
func TestAClaudeLaunchIsLeftAlone(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)

	got := w.run(`ccy_agent_options 2>"$OUT/err"; echo "rc=$?"
echo "flags=$NO_BUS_MODE $NO_SUPERVISE_MODE $CLAUDE_ARGS_BEFORE_SEPARATOR"
echo "runargs=${#CCY_AGENT_RUN_ARGS[@]}"
`)
	checkAgentEqual(t, "options, flags and container arguments", got.stdout, "rc=0\nflags=false false \nrunargs=0\n")

	command := w.run(`CLAUDE_CMD_ARGS=(--append-system-prompt "hello there" --resume)
ccy_agent_command >"$OUT/banner"
(IFS='|'; echo "${CCY_AGENT_CMD[*]}") >"$OUT/cmd"
CLAUDE_CMD_ARGS=()
ccy_agent_command | awk 'NR == 3'
`)
	banner := agentRule + "\nExecuting Claude Code with arguments:\n  claude --dangerously-skip-permissions --append-system-prompt hello there --resume\n" + agentRule + "\n\n"

	checkAgentEqual(t, "the banner is the launcher's", w.outText("banner"), banner)
	checkAgentEqual(t, "the command is claude's", w.outText("cmd"),
		"claude|--dangerously-skip-permissions|--append-system-prompt|hello there|--resume\n")
	checkAgentEqual(t, "an empty argument list keeps the banner's trailing space", command.stdout, "  claude --dangerously-skip-permissions \n")
}

// What opencode cannot be given is refused (64), naming it: the options that need the bus kit or the
// supervisor, a session limit, and a bare first message (opencode reads it as its project
// directory); the value of a flag is not a first message.
func TestOpencodeRefusesWhatItCannotBeGiven(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ set, named string }{
		{"HEADLESS_MODE=true", "--headless"},
		{"SUPERVISE_MODE=true", "--supervise"},
		{"TEAMS_GIVEN=true", "--teams"},
		{"OPT_MAX_AGE=2h", "a session limit"},
		{"OPT_RUN_FOR=2h", "a session limit"},
		{"OPT_UNTIL=2h", "a session limit"},
		{"CCY_MAX_AGE=2h", "a session limit"},
		{`CLAUDE_ARGS=("fix it" --model x)`, "give it with --prompt"},
	} {
		w := newAgentWorld(t)
		w.key("OPENROUTER_API_KEY", "sk-test-value\n", 0o600)

		got := w.run("CCY_AGENT=opencode\n" + c.set + "\nccy_agent_options 2>\"$OUT/err\"; echo $?\n")

		checkAgentEqual(t, c.set+" is refused", got.stdout, "64\n")
		checkAgentContains(t, c.set+" is named", w.outText("err"), "--opencode cannot be used with ")
		checkAgentContains(t, c.set+" is named", w.outText("err"), c.named)
	}

	w := newAgentWorld(t)
	w.key("OPENROUTER_API_KEY", "sk-test-value\n", 0o600)

	got := w.run("CCY_AGENT=opencode\nCLAUDE_ARGS=(--model openrouter/x)\nccy_agent_options 2>\"$OUT/err\"; echo $?\n")
	checkAgentEqual(t, "a flag's value is not a first message", got.stdout, "0\n")
}

// An opencode launch needs a model provider key that is what it should be: a regular file, not a
// link, mode 0600, named for the variable opencode reads, of one non-blank line with a Unix line
// ending. A file in the directory that is not one fails the launch, and no key at all fails with how to
// add one.
func TestOpencodeNeedsAUsableProviderKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		label, named string
		setup        func(w *agentWorld)
	}{
		{"no key", "_API_KEY", func(*agentWorld) {}},
		{"no key directory", "", func(w *agentWorld) {
			if err := os.Remove(w.keysDir); err != nil {
				t.Fatal(err)
			}
		}},
		{"a key others can read", "mode 0600", func(w *agentWorld) { w.key("OPENROUTER_API_KEY", "sk-x\n", 0o644) }},
		{"a key of two lines", "", func(w *agentWorld) { w.key("OPENROUTER_API_KEY", "one\ntwo\n", 0o600) }},
		{"an empty key", "", func(w *agentWorld) { w.key("OPENROUTER_API_KEY", "", 0o600) }},
		{"a blank key", "", func(w *agentWorld) { w.key("OPENROUTER_API_KEY", "   \n", 0o600) }},
		{"a Windows line ending", "", func(w *agentWorld) { w.key("OPENROUTER_API_KEY", "sk-x\r\n", 0o600) }},
		{"a key that is a link", "", func(w *agentWorld) {
			w.key("ANTHROPIC_API_KEY", "sk-test-value\n", 0o600)

			if err := os.Symlink(filepath.Join(w.keysDir, "ANTHROPIC_API_KEY"), filepath.Join(w.keysDir, "OPENAI_API_KEY")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, bad := range []string{"lower_api_key", "PATH", "GH_TOKEN", "OPENROUTER_API_KEY.bak"} {
		cases = append(cases, struct {
			label, named string
			setup        func(w *agentWorld)
		}{"a file named " + bad + " is refused, not skipped", "", func(w *agentWorld) { w.key(bad, "sk-test-value\n", 0o600) }})
	}

	for _, c := range cases {
		w := newAgentWorld(t)
		c.setup(w)

		got := w.run("CCY_AGENT=opencode\nccy_agent_options 2>\"$OUT/err\"; echo $?\n")

		checkAgentEqual(t, c.label+" fails the launch", got.stdout, "1\n")
		checkAgentContains(t, c.label+": what it says", w.outText("err"), c.named)
	}

	w := newAgentWorld(t)
	got := w.run("CCY_AGENT=opencode\nccy_agent_options 2>\"$OUT/err\"; echo $?\n")
	checkAgentEqual(t, "no key", got.stdout, "1\n")
	checkAgentContains(t, "the message names the directory", w.outText("err"), w.keysDir+" holds none")
}

// With keys the launch passes: each key goes to the container by name only, there is no bus kit,
// supervisor or claude flag check, and opencode runs with --auto, the prompt and the arguments,
// not claude's.
func TestAnOpencodeLaunchWithKeysRunsOpencodeWithTheKeysByName(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)
	w.key("ANTHROPIC_API_KEY", "sk-ant-test\n", 0o600)
	w.key("OPENROUTER_API_KEY", "sk-or-test\n", 0o600)

	got := w.run(`CCY_AGENT=opencode
ccy_agent_options 2>"$OUT/err"; echo "rc=$?"
echo "runargs=${CCY_AGENT_RUN_ARGS[*]}"
echo "flags=$NO_BUS_MODE $NO_SUPERVISE_MODE $CLAUDE_ARGS_BEFORE_SEPARATOR"
CLAUDE_ARGS=(--model openrouter/x) CLAUDE_CMD_ARGS=(--append-system-prompt startup)
PROMPT_TEXT="fix the bug"
ccy_agent_command >/dev/null
echo "cmd=$(IFS='|'; echo "${CCY_AGENT_CMD[*]}")"
echo "banner=$(ccy_agent_command | awk 'NR == 2')"
`)

	checkAgentEqual(t, "two keys pass, by name, with opencode's command", got.stdout,
		"rc=0\nrunargs=-e ANTHROPIC_API_KEY -e OPENROUTER_API_KEY\nflags=true true 0\n"+
			"cmd=opencode|--auto|--prompt|fix the bug|--model|openrouter/x\nbanner=Executing opencode with arguments:\n")
}

// The run goes through the network policy with its arguments as given, and the engine alone gets
// each key's value: after the run no key is set in the launcher, nothing it starts later inherits
// one, and --debug's set -x never shows one while the engine call is still traced.
func TestTheEngineAloneGetsTheKeysAndTheLauncherNeverHoldsThem(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)
	w.key("ANTHROPIC_API_KEY", "sk-ant-test\n", 0o600)
	w.key("OPENROUTER_API_KEY", "sk-or-test\n", 0o600)

	got := w.run(`CCY_AGENT=opencode
ccy_agent_options 2>"$OUT/err"
CONTAINER_ENGINE=podman CONTAINER_NAME=proj_yolo IMAGE_NAME=img
_ccy-network-policy() { env >"$OUT/child-env"; printf '%s\n' "$@" >"$OUT/child-args"; }
ccy_agent_container run --rm img; echo "run=$?"
echo "after=${ANTHROPIC_API_KEY-unset} ${OPENROUTER_API_KEY-unset}"
echo "inherit=$(env | grep -c -E '^(ANTHROPIC|OPENROUTER)_API_KEY=')"
_ccy-network-policy() { env >"$OUT/child-env"; }
(set -x; ccy_agent_container run) 2>"$OUT/trace"
(set -x; ccy_agent_container run 2>"$OUT/discard"; case $- in *x*) echo "traced=on" ;; *) echo "traced=off" ;; esac)
`)

	checkAgentEqual(t, "the run's status, no key held after it, none inherited", got.stdout,
		"run=0\nafter=unset unset\ninherit=0\ntraced=on\n")

	trace := w.outText("trace")
	for _, secret := range []string{"sk-ant-test", "sk-or-test"} {
		if strings.Contains(trace, secret) {
			t.Errorf("under set -x the trace shows %s", secret)
		}
	}

	if !regexp.MustCompile(`(?m)^\++ ccy_network_policy_launch run$`).MatchString(trace) {
		t.Errorf("the trace does not show the engine call: %s", trace)
	}

	checkAgentContains(t, "the engine gets the key", w.outText("child-env"), "\nOPENROUTER_API_KEY=sk-or-test\n")
}

// The launch passes the engine's run to the policy as given, and a run that cannot start with every
// key is refused rather than started without one: a failed run's status comes back, a key blank or
// gone since the check stops it before the engine starts, and a policy that is not installed names
// the play.
func TestARunThatCannotHoldEveryKeyOrThePolicyDoesNotStart(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)
	w.key("ANTHROPIC_API_KEY", "sk-ant-test\n", 0o600)
	w.key("OPENROUTER_API_KEY", "sk-or-test\n", 0o600)

	got := w.run(`CCY_AGENT=opencode
ccy_agent_options 2>"$OUT/err"
CONTAINER_ENGINE=podman CONTAINER_NAME=proj_yolo IMAGE_NAME=img
_ccy-network-policy() { printf '%s\n' "$@" >"$OUT/child-args"; }
ccy_agent_container run --rm img; echo "run=$?"
_ccy-network-policy() { return 3; }
ccy_agent_container run; echo "failed=$?"
_ccy-network-policy() { echo started >"$OUT/started"; }
: >"$CCY_ROOT/provider-keys/OPENROUTER_API_KEY"
ccy_agent_container run 2>"$OUT/blank"; echo "blank=$?"
(set -x; ccy_agent_container run 2>"$OUT/blank-traced"; case $- in *x*) echo "tracedafterrefusal=on" ;; *) echo "tracedafterrefusal=off" ;; esac)
rm "$CCY_ROOT/provider-keys/OPENROUTER_API_KEY"
ccy_agent_container run 2>"$OUT/gone"; echo "gone=$?"
printf 'sk-or-test\n' >"$CCY_ROOT/provider-keys/OPENROUTER_API_KEY"
unset -f _ccy-network-policy
PATH="$OUT/empty-bin" ccy_agent_container run 2>"$OUT/uninstalled"; echo "uninstalled=$?"
`)

	// A refusal under --debug's set -x gives the trace back: it was paused while the keys were read.
	checkAgentEqual(t, "the statuses", got.stdout, "run=0\nfailed=3\nblank=1\ntracedafterrefusal=on\ngone=1\nuninstalled=1\n")
	checkAgentEqual(t, "the run goes through the policy, its arguments as given", w.outText("child-args"),
		"launch\n--name\nproj_yolo\n--image\nimg\n--\npodman\nrun\n--rm\nimg\n")

	if _, err := rootfs.Stat(filepath.Join(w.out, "started")); err == nil {
		t.Error("the engine was started without a key that was blank or gone")
	}

	checkAgentContains(t, "a blank key is named", w.outText("blank"), "OPENROUTER_API_KEY could not be read, or is blank: not starting")
	checkAgentContains(t, "the play is named", w.outText("uninstalled"), "_ccy-network-policy is not installed")
	checkAgentContains(t, "the play is named", w.outText("uninstalled"), "play-claude-yolo.yml")
}

// --connect and --disconnect change the network, then refresh the live sessions' policies; both at
// once are refused with nothing changed, and a failure's status comes back without the refresh
// after a failed change.
func TestConnectAndDisconnectRefreshTheLiveSessionsPolicies(t *testing.T) {
	t.Parallel()

	w := newAgentWorld(t)

	got := w.run(`connect_to_network() { echo "connect $*" >>"$OUT/net"; return "${net_rc:-0}"; }
disconnect_from_network() { echo "disconnect $*" >>"$OUT/net"; return "${net_rc:-0}"; }
_ccy-network-policy() { echo "policy $*" >>"$OUT/net"; return "${policy_rc:-0}"; }
net() { tr '\n' '|' <"$OUT/net"; : >"$OUT/net"; }
: >"$OUT/net"
ccy_network_change true true a b 2>"$OUT/err"; echo "both $? [$(net)]"
ccy_network_change true false a b; echo "connect $? [$(net)]"
ccy_network_change false true a b; echo "disconnect $? [$(net)]"
net_rc=4 ccy_network_change true false a b; echo "connectfail $? [$(net)]"
net_rc=4 ccy_network_change false true a b; echo "disconnectfail $? [$(net)]"
policy_rc=5 ccy_network_change false true a b; echo "refreshfail $? [$(net)]"
`)

	checkAgentEqual(t, "the calls", got.stdout,
		"both 1 []\nconnect 0 [connect a _yolo ccy|policy refresh|]\ndisconnect 0 [disconnect b _yolo ccy|policy refresh|]\n"+
			"connectfail 4 [connect a _yolo ccy|]\ndisconnectfail 4 [disconnect b _yolo ccy|]\nrefreshfail 5 [disconnect b _yolo ccy|policy refresh|]\n")
}

func agentLauncherCount(lines []string, match func(string) bool) int {
	n := 0

	for _, line := range lines {
		if match(line) {
			n++
		}
	}

	return n
}

// agentLauncherLast is the number of the last line that matches, or 0.
func agentLauncherLast(lines []string, match func(string) bool) int {
	last := 0

	for i, line := range lines {
		if match(line) {
			last = i + 1
		}
	}

	return last
}

// The launcher calls the library where the flag is meant to act: the parse's last branch is the
// flag, the options follow the parse before the bus and flag checks, the container runs the chosen
// agent through the key hand-over with the keys' arguments, and --connect and --disconnect go through
// the policy refresh and nothing else connects or disconnects; the flag is offered in the did-you-mean
// list and named in --help.
func TestTheLauncherCallsTheAgentChoiceWhereTheFlagIsMeantToAct(t *testing.T) {
	t.Parallel()

	lines := strings.Split(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")), "\n")
	exact := func(text string) func(string) bool { return func(l string) bool { return l == text } }
	contains := func(text string) func(string) bool { return func(l string) bool { return strings.Contains(l, text) } }
	connects := regexp.MustCompile(`^ *(dis)?connect_(to|from)_network `)

	for _, c := range []struct {
		label string
		match func(string) bool
		want  int
	}{
		{"the parse's last branch is the flag", exact(`        ccy_agent_arg "$arg"`), 1},
		{"the container runs the chosen agent", exact(`    "${CCY_AGENT_CMD[@]}" || container_rc=$?`), 1},
		{"the run goes through the key hand-over", contains(`GH_TOKEN="$GH_TOKEN" ccy_agent_container run `), 1},
		{"--connect and --disconnect go through the policy refresh", exact(`    ccy_network_change "$CONNECT_MODE" "$DISCONNECT_MODE" "$CONNECT_NETWORK" "$DISCONNECT_NETWORK"`), 1},
		{"nothing else connects or disconnects", connects.MatchString, 0},
		{"the keys' -e arguments are in the run", contains(`"${CCY_AGENT_RUN_ARGS[@]}"`), 1},
		{"--opencode is offered in the did-you-mean list", contains("--prevent --opencode --help"), 1},
		{"a saved team a no-bus quick launch kept is written back", exact(`LAST_TEAMS="${CCY_SEATS:-${quick_kept_team:-}}"`), 1},
		{"--help names both spellings", func(l string) bool { return strings.HasPrefix(l, "  --opencode, -oc ") }, 1},
	} {
		if got := agentLauncherCount(lines, c.match); got != c.want {
			t.Errorf("%s: %d lines, want %d", c.label, got, c.want)
		}
	}

	options := agentLauncherLast(lines, exact("ccy_agent_options || exit $?"))
	bus := agentLauncherLast(lines, func(l string) bool { return strings.HasPrefix(l, "ccy_no_bus_check ") })
	flags := agentLauncherLast(lines, exact("suspect_flags=()"))

	if options == 0 || options >= bus || bus >= flags {
		t.Errorf("the options must follow the parse, before the bus and flag checks: options %d, bus check %d, flag check %d", options, bus, flags)
	}
}
