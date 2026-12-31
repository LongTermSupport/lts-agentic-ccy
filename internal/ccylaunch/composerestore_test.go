package ccylaunch

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-compose-restore.bash: the questions that would start a project's compose
// services, in lib/network-management.bash (_do_compose_start, ccy_compose_answer, ccy_compose_up).
// The real libraries run through bash against stubs on PATH: a compose command that fails a set
// number of times and logs each `up -d`, the checkout-pin helper, and a sleep that does not wait.

// composeStubs are the programs the compose code calls, keyed by name. podman-compose logs each
// `up -d` and fails the first STUB_UP_FAILS of them; the engine lists a network's running
// containers (none until an `up -d` has happened, then STUB_CONTAINERS, default one).
var composeStubs = map[string]string{
	"podman-compose": `#!/usr/bin/env bash
if [ "$1" = ps ]; then [ -z "${STUB_PS:-}" ] || echo "$STUB_PS"; exit 0; fi
echo "$*" >>"$STUB_STATE/ups"
n=$(wc -l <"$STUB_STATE/ups")
[ "$n" -gt "${STUB_UP_FAILS:-0}" ] || { echo "compose: could not start" >&2; exit 1; }
`,
	"ccy-teams": `#!/usr/bin/env bash
case "$3" in
    compose) [ -z "${STUB_PIN_REFUSE:-}" ] || { echo "pin: the compose files changed since they were approved" >&2; exit 1; } ;;
    compose-files)
        printf '%s\0' -f /pinned/compose.yml --env-file /pinned/env >"$5/args"
        [ -z "${STUB_PIN_FILES_FAIL:-}" ] || { echo "pin: the compose files could not be copied" >&2; exit 1; } ;;
esac
`,
	"sleep": "#!/usr/bin/env bash\nexit 0\n",
	"podman": `#!/usr/bin/env bash
case "$1 $2" in
    "ps --quiet")
        if [ -s "$STUB_STATE/ups" ]; then n=${STUB_CONTAINERS:-1}; else n=${STUB_RUNNING:-0}; fi
        [ "$n" = 0 ] || echo 0123456789ab ;;
    "network ls") cat "$STUB_STATE/networks" 2>/dev/null ;;
    "inspect "*)
        case "$*" in *State.Running*) echo true ;; *) echo "net-A " ;; esac ;;
esac
`,
}

// composeCall runs _do_compose_start in a subshell, as many times as STUB_CALLS says, with the
// answers on its stdin. A call that ends the launch (exit) leaves only its exit status, printed as
// exit=. $2 is the state directory; the person is a terminal answering when TEST_PERSON is set.
const composeCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/unattended-stop.bash" || exit 91
source "$1/lib/session-registry.bash" || exit 92
source "$1/lib/network-policy.bash" || exit 93
source "$1/lib/network-management.bash" || exit 94
container_cmd() { podman "$@"; }
export STUB_STATE=$2 CONTAINER_ENGINE=podman CONFIG_TEMP=$2/tmp CCY_UNATTENDED_STOP_FILE=$2/stopfile
mkdir -p "$CONFIG_TEMP" "$2/project" && cd "$2/project" || exit 95
[ -n "${NO_COMPOSE_FILE:-}" ] || : >compose.yml
: >"$2/ups"
if [ -n "${TEST_PERSON:-}" ]; then ccy_nobody_to_ask() { [[ "${HEADLESS_MODE:-false}" == true ]]; }; fi
calls() (
    for _ in $(seq "${STUB_CALLS:-1}"); do
        case "${VERB:-start}" in
            check) check_and_start_compose_services net-A project-A ;;
            offer) offer_compose_start net-A project-A ;;
            *) _do_compose_start net-A project-A ;;
        esac
        printf 'rc=%s outcome=[%s]\n' "$?" "${CCY_COMPOSE_OUTCOME:-}"
    done
)
if [ -n "${TEST_TTY:-}" ]; then calls; else calls <"$2/answers"; fi
printf 'exit=%s\n' "$?"
printf 'ups=%s\n' "$(wc -l <"$2/ups")"
printf 'upargs=[%s]\n' "$(cat "$2/ups")"
printf 'tmpleft=[%s]\n' "$(ls -A "$CONFIG_TEMP")"
if [ -e "$2/stopfile" ]; then printf 'stop=[%s]\n' "$(cat "$2/stopfile")"; fi
`

type composeWorld struct {
	*sshWorld
	state string
}

func newComposeWorld(t *testing.T) *composeWorld {
	t.Helper()

	w := &composeWorld{sshWorld: newSSHWorld(t)}
	w.state = filepath.Join(w.scratch, "state")

	if err := os.MkdirAll(w.state, 0o700); err != nil {
		t.Fatal(err)
	}

	for name, body := range composeStubs {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// composeCase is one run of the call: the environment (COMPOSE_MODE and the rest), what a person
// types, and what must and must not be in the output.
type composeCase struct {
	name    string
	env     []string
	answers string
	want    []string
	wantNot []string
}

func runComposeCases(t *testing.T, cases []composeCase) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			if err := rootfs.WriteFile(filepath.Join(w.state, "answers"), []byte(tc.answers), 0o600); err != nil {
				t.Fatal(err)
			}

			res := w.run(composeCall, tc.env, w.state)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			// Every compose copy made in CONFIG_TEMP is removed again, whatever the answer.
			expectText(t, res.stdout+res.stderr, append(append([]string{}, tc.want...), "tmpleft=[]"), tc.wantNot)
		})
	}
}

func TestComposeStartWithNobodyToAskStartsOnceAndSaysWhyItDidNotAsk(t *testing.T) {
	t.Parallel()

	runComposeCases(t, []composeCase{
		{
			name: "no terminal: one up, started, the reason said, no question",
			env:  []string{"COMPOSE_MODE=start"},
			want: []string{"Starting the compose services without asking (--compose start)", "rc=0 outcome=[started]", "exit=0", "ups=1"},
			// A question would be printed by read -p only on a terminal; its absence is the exit being 0.
		},
		{
			name: "a fresh launch whose stack will not start ends with the reason, after one try",
			env:  []string{"COMPOSE_MODE=start", "STUB_UP_FAILS=99"},
			want: []string{"could not be started", "--compose start", "exit=1", "ups=1"},
			// The call never returns: no rc= line.
			wantNot: []string{"rc="},
		},
	})
}

func TestComposeUpIsGivenThePinnedArgumentsOrNotRun(t *testing.T) {
	t.Parallel()

	runComposeCases(t, []composeCase{
		{
			name: "up receives the pinned words",
			env:  []string{"COMPOSE_MODE=start"},
			want: []string{"upargs=[-f /pinned/compose.yml --env-file /pinned/env up -d]", "ups=1"},
		},
		{
			name: "no pinned copy, no up",
			env:  []string{"COMPOSE_MODE=start", "STUB_PIN_FILES_FAIL=1"},
			want: []string{"could not be started", "exit=1", "ups=0"},
		},
	})
}

func TestComposeStartInARestoreTriesAgainAndThenAsksInThePane(t *testing.T) {
	t.Parallel()

	person := []string{"COMPOSE_MODE=start", "SESSION_RESTORE=true", "CCY_COMPOSE_UP_RETRY_SECONDS=0", "TEST_PERSON=yes"}

	runComposeCases(t, []composeCase{
		{
			name: "failures that pass are retried until it starts, three tries, nothing asked",
			env:  append(append([]string{}, person...), "STUB_UP_FAILS=2"),
			want: []string{"rc=0 outcome=[started]", "ups=3", "try 1 of 3", "try 2 of 3"},
			wantNot: []string{
				"holds no compose answer", "did not start after",
			},
		},
		{
			name:    "a stack that keeps failing carries on, asks in the pane, and a no records nothing",
			env:     append(append([]string{}, person...), "STUB_UP_FAILS=99"),
			answers: "n\n",
			want:    []string{"rc=1 outcome=[]", "exit=0", "ups=3", "The compose services did not start after 3 tries", "Skipping compose startup"},
		},
		{
			name:    "a yes at the pane's question after failures tries again and reports started",
			env:     append(append([]string{}, person...), "STUB_UP_FAILS=3"),
			answers: "y\n",
			want:    []string{"rc=0 outcome=[started]", "ups=4", "Compose services started"},
		},
	})
}

func TestComposeAnswersAreTakenAsTheModeOrThePersonGivesThem(t *testing.T) {
	t.Parallel()

	person := "TEST_PERSON=yes"

	runComposeCases(t, []composeCase{
		{
			name: "skip leaves the services stopped and records declined",
			env:  []string{"COMPOSE_MODE=skip"},
			want: []string{"Not starting the compose services (--compose skip)", "rc=1 outcome=[declined]", "ups=0"},
		},
		{
			name: "ask with no terminal stops the launch by name and starts nothing",
			env:  []string{"COMPOSE_MODE=ask"},
			want: []string{"compose-start", "--compose start", "exit=88", "ups=0"},
		},
		{
			name: "ask with --headless on a terminal is refused too",
			env:  []string{"COMPOSE_MODE=ask", "HEADLESS_MODE=true", person},
			want: []string{"compose-start", "exit=88", "ups=0"},
		},
		{
			name:    "a person's y starts it",
			env:     []string{person},
			answers: "y\n",
			want:    []string{"rc=0 outcome=[started]", "ups=1"},
		},
		{
			name:    "Enter takes the default yes",
			env:     []string{person},
			answers: "\n",
			want:    []string{"rc=0 outcome=[started]", "ups=1"},
		},
		{
			name:    "a person's n declines, starts nothing and records declined",
			env:     []string{person},
			answers: "n\n",
			want:    []string{"rc=1 outcome=[declined]", "ups=0"},
		},
		{
			name:    "a typo is asked again, never taken",
			env:     []string{person},
			answers: "maybe\ny\n",
			want:    []string{"Invalid choice", "rc=0 outcome=[started]", "ups=1"},
		},
		{
			name: "an answer that is none of start, skip or ask is refused and nothing starts",
			env:  []string{"COMPOSE_MODE=maybe"},
			want: []string{"takes start, skip or ask", "exit=1", "ups=0"},
		},
		{
			name:    "a no is asked once per launch: the second offer is answered N unasked",
			env:     []string{person, "STUB_CALLS=2"},
			answers: "n\n",
			want:    []string{"Not asking again", "ups=0"},
		},
	})
}

func TestComposeARestoreWithNoRecordedAnswerSaysWhyBeforeItAsks(t *testing.T) {
	t.Parallel()

	person := []string{"TEST_PERSON=yes", "SESSION_RESTORE=true"}

	runComposeCases(t, []composeCase{
		{
			name:    "it says the record holds no compose answer and why, once, then asks",
			env:     person,
			answers: "y\n",
			want:    []string{"holds no compose answer", "older than 3.89.1", "rc=0 outcome=[started]"},
		},
		{
			name:    "a provisioned record's pane names that, not the version",
			env:     append(append([]string{}, person...), "CCY_RESTORE_NO_COMPOSE_WHY=provisioned-without-one"),
			answers: "y\n",
			want:    []string{"(provisioned-without-one)"},
			wantNot: []string{"older than 3.89.1"},
		},
	})
}

func TestComposeTheSaidReasonAppearsOnce(t *testing.T) {
	t.Parallel()

	w := newComposeWorld(t)

	if err := rootfs.WriteFile(filepath.Join(w.state, "answers"), []byte("y\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := w.run(composeCall, []string{"TEST_PERSON=yes", "SESSION_RESTORE=true"}, w.state)
	if res.code != 0 {
		t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	if got := strings.Count(res.stdout+res.stderr, "holds no compose answer"); got != 1 {
		t.Errorf("the reason was said %d times, want once: %s", got, res.stdout+res.stderr)
	}
}

func TestComposeServicesAlreadyUpAreNeverAskedAbout(t *testing.T) {
	t.Parallel()

	runComposeCases(t, []composeCase{
		{
			name: "containers up and a compose file: outcome running, nothing asked or started",
			env:  []string{"VERB=check", "STUB_RUNNING=2"},
			want: []string{"rc=0 outcome=[running]", "ups=0"},
		},
		{
			name: "containers up and no compose file: no outcome",
			env:  []string{"VERB=check", "STUB_RUNNING=2", "NO_COMPOSE_FILE=1"},
			want: []string{"rc=0 outcome=[]", "ups=0"},
		},
		{
			name: "containers down and --compose start: started without a question",
			env:  []string{"VERB=check", "COMPOSE_MODE=start"},
			want: []string{"Network exists but no containers are running", "Starting the compose services without asking", "rc=0 outcome=[started]", "ups=1"},
		},
		{
			name: "a saved network that is gone but services up: running, nothing asked",
			env:  []string{"VERB=offer", "STUB_PS=cid1"},
			want: []string{"rc=0 outcome=[running]", "ups=0"},
		},
	})
}

func TestComposeAChangedComposeFileStopsARestoreUntilApprovedAgain(t *testing.T) {
	t.Parallel()

	runComposeCases(t, []composeCase{
		{
			name: "a restore whose compose file changed since approval stops 88, never runs up and says what to run",
			env:  []string{"COMPOSE_MODE=start", "SESSION_RESTORE=true", "CCY_UNATTENDED_LAUNCH=true", "STUB_PIN_REFUSE=1"},
			want: []string{"changed since they were approved", "stop=[compose-unapproved", "ccy-teams approve compose", "exit=88", "ups=0"},
		},
		{
			name: "approved again, the same restore starts it with one up",
			env:  []string{"COMPOSE_MODE=start", "SESSION_RESTORE=true", "CCY_UNATTENDED_LAUNCH=true"},
			want: []string{"rc=0 outcome=[started]", "ups=1"},
		},
	})
}

// recordCall registers a session record for the project, sets the outcome, and runs
// ccy_compose_record_outcome with ccy_tmux_current_session answering from $2/session. It prints the
// call's status and what the record holds after.
const recordCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 92
source "$1/lib/network-management.bash" || exit 94
export HOME=$2 CCY_STATE_DIR=$2/ccy
mkdir -p "$2/project" && cd "$2/project" || exit 95
ccy_tmux_current_session() { if [ -e "$2/session" ]; then cat "$2/session"; fi; }
ccy_registry_write session-1 "$PWD" /launcher ccy yes --network net-A --token t1 || exit 96
CCY_COMPOSE_OUTCOME=${OUTCOME:-}
ccy_compose_record_outcome
printf 'rc=%s\n' "$?"
ccy_registry_read "$(ccy_registry_dir)/session-1"
printf 'compose=[%s] args=[%s]\n' "$REC_COMPOSE" "${REC_ARGS[*]}"
`

func TestComposeTheOutcomeIsRecordedInThisSessionsRecordAndNowhereElse(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		session string
		env     []string
		want    []string
	}{
		{
			"an outcome goes into this session's record and leaves the args as they were",
			"session-1\n",
			[]string{"OUTCOME=started"},
			[]string{"rc=0", "compose=[started]", "args=[--network net-A --token t1]", "Recorded compose=started for session session-1"},
		},
		{
			"no outcome writes nothing", "session-1\n", nil,
			[]string{"rc=0", "compose=[]"},
		},
		{
			"no ccy session writes nothing and does not fail", "",
			[]string{"OUTCOME=started"},
			[]string{"rc=0", "compose=[]"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			if err := rootfs.WriteFile(filepath.Join(w.state, "session"), []byte(tc.session), 0o600); err != nil {
				t.Fatal(err)
			}

			res := w.run(strings.ReplaceAll(recordCall, `"$2/session"`, `"`+filepath.Join(w.state, "session")+`"`), tc.env, w.state)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, nil)
		})
	}
}

// argsCall runs the launcher's own option state and argument loop (from FORCE_REBUILD to the
// loop's end) and its check for a value-taking option left dangling, over the words after the
// library root, and prints what --compose left in COMPOSE_MODE and what went on to claude.
const argsCall = `print_error() { printf 'ERROR: %%s\n' "$*" >&2; }
ccy_agent_arg() { return 1; }
run() {
` + "%s" + `
` + "%s" + `
}
(run "${@:2}"; printf 'mode=%%s claude=[%%s]\n' "$COMPOSE_MODE" "${CLAUDE_ARGS[*]}")
printf 'exit=%%s\n' "$?"
`

func TestComposeTheLaunchersFlagTakesStartSkipOrAskAndNothingElse(t *testing.T) {
	t.Parallel()

	text := launcherText(t)
	loop := "FORCE_REBUILD=false\n" + launcherSpan(t, text, "FORCE_REBUILD=false\n", "\ndone\n") + "\ndone\n"
	dangling := "for _ccy_dangling in " + launcherSpan(t, text, "for _ccy_dangling in ", "unset _ccy_dangling\n") + "unset _ccy_dangling\n"
	script := fmt.Sprintf(argsCall, loop, dangling)

	for _, tc := range []struct {
		name  string
		words []string
		want  []string
	}{
		{"without the flag the answer is ask", nil, []string{"mode=ask", "exit=0"}},
		{"start", []string{"--compose", "start"}, []string{"mode=start", "exit=0"}},
		{"skip", []string{"--compose", "skip"}, []string{"mode=skip", "exit=0"}},
		{"ask", []string{"--compose", "ask"}, []string{"mode=ask", "exit=0"}},
		{"the last one given wins", []string{"--compose", "skip", "--compose", "start"}, []string{"mode=start", "exit=0"}},
		{
			"a value that is none of them is refused with 64 and says what it takes",
			[]string{"--compose", "maybe"},
			[]string{"--compose takes start, skip or ask, not 'maybe'", "exit=64"},
		},
		{
			"the flag at the end of the line is refused for want of a value",
			[]string{"--compose"},
			[]string{"--compose needs a value", "exit=1"},
		},
		{
			"after -- the flag is claude's, never ccy's",
			[]string{"--", "--compose", "start"},
			[]string{"mode=ask", "claude=[--compose start]", "exit=0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			res := w.run(script, nil, tc.words...)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, nil)
		})
	}
}

// onTerminal runs script as a file under a pseudo-terminal made by script(1), answers on its
// input, in the world's environment: the one way a test can make stdin a terminal for real.
func (w *sshWorld) onTerminal(script, answers string, extra []string, words ...string) bashResult {
	w.t.Helper()

	driver := filepath.Join(w.scratch, "driver.bash")
	if err := rootfs.WriteFile(driver, []byte(script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	quoted := make([]string, 0, len(words)+2)
	for _, word := range append([]string{driver, w.lib}, words...) {
		quoted = append(quoted, "'"+strings.ReplaceAll(word, "'", `'\''`)+"'")
	}

	cmd := exec.CommandContext(w.t.Context(), "script", "-qefc", "bash "+strings.Join(quoted, " "), "/dev/null")
	cmd.Stdin = strings.NewReader(answers)
	cmd.Dir = w.scratch
	cmd.Env = w.environ(append([]string{
		"PATH=" + w.bin + ":" + os.Getenv("PATH"),
		"HOME=" + w.scratch,
	}, extra...)...)

	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("script did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout = strings.ReplaceAll(out.String(), "\r", "")

	return res
}

// whoCall prints, for each of the three questions, the answer the libraries give.
const whoCall = `source "$1/lib/common-pure.bash" || exit 90
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
ccy_nobody_to_ask && echo nobody=yes || echo nobody=no
ccy_launch_unattended && echo unattended=yes || echo unattended=no
ccy_prompt_refuse token-select "Launch with --token NAME."
ccy_args_headless "${@:2}" && echo args-headless=yes || echo args-headless=no
`

func TestComposeWhoCanAnswerALaunchQuestion(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		terminal bool
		env      []string
		words    []string
		want     []string
	}{
		{
			"stdin that is not a terminal is nobody", false, nil, nil,
			[]string{"nobody=yes", "unattended=yes", "args-headless=no"},
		},
		{
			"a terminal is someone, and a person's launch is attended", true, nil, nil,
			[]string{"nobody=no", "unattended=no"},
		},
		{
			"a --headless launch on a terminal is nobody: its input is the session's", true,
			[]string{"HEADLESS_MODE=true"},
			nil,
			[]string{"nobody=yes", "unattended=yes"},
		},
		{
			"a restore on a terminal has someone who may attach, yet the launch is unattended", true,
			[]string{"CCY_UNATTENDED_LAUNCH=true"},
			nil,
			[]string{"nobody=no", "unattended=yes"},
		},
		{
			"a refusal names the prompt and what to launch with instead", false, nil, nil,
			[]string{"ccy stopped at its token-select question", "Launch with --token NAME."},
		},
		{
			"--headless among the launcher's arguments is seen", false, nil,
			[]string{"--network", "n", "--headless"},
			[]string{"args-headless=yes"},
		},
		{
			"after -- the word is claude's", false, nil,
			[]string{"--", "--headless"},
			[]string{"args-headless=no"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			var res bashResult
			if tc.terminal {
				res = w.onTerminal(whoCall, "", tc.env, tc.words...)
			} else {
				res = w.run(whoCall, tc.env, tc.words...)
			}

			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, nil)
		})
	}
}

func TestComposeAPersonOnATerminalIsAskedAndTheirAnswerTaken(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		answers string
		want    []string
	}{
		{"y starts it after asking", "y\n", []string{"Start services with", "rc=0 outcome=[started]", "ups=1"}},
		{"Enter takes the default yes", "\n", []string{"rc=0 outcome=[started]", "ups=1"}},
		{"n declines and starts nothing", "n\n", []string{"rc=1 outcome=[declined]", "ups=0"}},
		{"a typo is asked again", "maybe\ny\n", []string{"Invalid choice", "rc=0 outcome=[started]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			res := w.onTerminal(composeCall, tc.answers, []string{"TEST_TTY=1"}, w.state)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s", res.code, res.stdout)
			}

			expectText(t, res.stdout, tc.want, nil)
		})
	}
}

// e2eCall seeds a session's restore record, runs the compose question as a launch does, then lets
// ccy_compose_record_outcome write what it noted, and prints what the record holds.
const e2eCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/unattended-stop.bash" || exit 91
source "$1/lib/session-registry.bash" || exit 92
source "$1/lib/network-policy.bash" || exit 93
source "$1/lib/network-management.bash" || exit 94
container_cmd() { podman "$@"; }
export STUB_STATE=$2 CONTAINER_ENGINE=podman CONFIG_TEMP=$2/tmp HOME=$2 CCY_STATE_DIR=$2/ccy
mkdir -p "$CONFIG_TEMP" "$2/project" && cd "$2/project" && : >compose.yml || exit 95
: >"$2/ups"
ccy_tmux_current_session() { echo session-1; }
if [ -n "${TEST_PERSON:-}" ]; then ccy_nobody_to_ask() { [[ "${HEADLESS_MODE:-false}" == true ]]; }; fi
ccy_registry_write --compose "${SEED_COMPOSE:-}" session-1 "$PWD" /launcher ccy yes --network net-A || exit 96
(_do_compose_start net-A project-A) <"$2/answers"
printf 'start-rc=%s\n' "$?"
CCY_COMPOSE_OUTCOME=${NOTED:-}
ccy_compose_record_outcome 2>/dev/null
ccy_registry_read "$(ccy_registry_dir)/session-1"
printf 'record compose=[%s]\n' "$REC_COMPOSE"
`

func TestComposeTheRecordHoldsWhatTheLaunchNotedAndAFailedRestoreLeavesItAlone(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		env     []string
		answers string
		want    []string
	}{
		{
			"a start noted by the compose code lands in the record",
			[]string{"COMPOSE_MODE=start", "NOTED=started"},
			"",
			[]string{"start-rc=0", "record compose=[started]"},
		},
		{"a restore whose stack will not start leaves the record at started", []string{
			"COMPOSE_MODE=start", "SESSION_RESTORE=true", "CCY_COMPOSE_UP_RETRY_SECONDS=0", "STUB_UP_FAILS=99",
			"TEST_PERSON=yes", "SEED_COMPOSE=started",
		}, "n\n", []string{"did not start after", "record compose=[started]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			if err := rootfs.WriteFile(filepath.Join(w.state, "answers"), []byte(tc.answers), 0o600); err != nil {
				t.Fatal(err)
			}

			res := w.run(e2eCall, tc.env, w.state)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, nil)
		})
	}
}

func TestComposeTheSavedNetworkQuestionIsAskedOnceAndANoStartsNothing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		answers string
		want    []string
	}{
		{"n", "n\n", []string{"rc=1 outcome=[declined]", "ups=0"}},
		{"N", "N\n", []string{"rc=1 outcome=[declined]", "ups=0"}},
		{"no", "no\n", []string{"rc=1 outcome=[declined]", "ups=0"}},
		{"y starts it once", "y\n", []string{"rc=0 outcome=[started]", "ups=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			res := w.onTerminal(composeCall, tc.answers, []string{"TEST_TTY=1", "VERB=offer"}, w.state)
			if res.code != 0 {
				t.Fatalf("the harness failed: rc %d: %s", res.code, res.stdout)
			}

			expectText(t, res.stdout, tc.want, nil)

			if got := strings.Count(res.stdout, "Start services with"); got != 1 {
				t.Errorf("the question was asked %d times, want once: %s", got, res.stdout)
			}
		})
	}
}
