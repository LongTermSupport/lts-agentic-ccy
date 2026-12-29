package ccylaunch

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports the library half of scripts/test-ccy-restart-request.bash of fedora-desktop: the supervisor's
// "restart this session" contract (lib/restart-request.bash). A supervisor inside the container asks
// for a restart by writing a JSON file and exiting 75; the launcher acts on it on the host, so the
// file is container-controlled input that ends up in a relaunch argv. Every refusal here is a way a
// bad or stale file could otherwise start a session, and the budget is what stops a crash loop from
// relaunching for ever.

// rrPrelude gives a case the libraries it tests. $1 is the folder holding lib/.
const rrPrelude = `LIBROOT="$1"; shift
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
for lib in common-pure ssh-handling session-registry restart-request; do
    source "$LIBROOT/lib/$lib.bash" || exit 90
done
`

const (
	rrSession = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	rrOld     = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	// rrClock is the instant the reader is judged at; a request is fresh within minutes of it.
	rrClock = "1790000100"
)

type rrWorld struct {
	*handoffWorld
	sentinel string
}

func newRRWorld(t *testing.T) *rrWorld {
	t.Helper()

	w := &rrWorld{handoffWorld: newHandoffWorld(t)}

	found := regexp.MustCompile(`(?m)^readonly SSH_AGENT_SENTINEL="([^"]*)"`).
		FindStringSubmatch(fileText(t, filepath.Join(w.lib, "lib", "ssh-handling.bash")))
	if found == nil {
		t.Fatal("lib/ssh-handling.bash has no SSH_AGENT_SENTINEL")
	}

	w.sentinel = found[1]

	return w
}

// run runs body after the prelude, in the project, with args as $1 and up.
func (w *rrWorld) run(body string, extraEnv []string, args ...string) bashResult {
	w.t.Helper()

	return w.bashIn(rrPrelude+body, w.environ(extraEnv...), append([]string{w.lib}, args...)...)
}

// file writes content under the scratch folder and gives its path.
func (w *rrWorld) file(name, content string) string {
	w.t.Helper()

	path := filepath.Join(w.scratch, name)
	if err := rootfs.WriteFile(path, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return path
}

func TestRestartRequestReaderAcceptsOnlyAFreshWellFormedRequest(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	errFile := filepath.Join(w.scratch, "reader.err")
	body := `out=$(ccy_restart_request_read "$1" ` + rrClock + ` 2>"$ERRF"); rc=$?
printf 'rc=%s out=%s err=%s' "$rc" "$out" "$([ -s "$ERRF" ] && echo yes || echo no)"
`
	upper := strings.ToUpper(rrSession)
	req := func(fields string) string { return `{"session_id": ` + fields }

	big := req(`"`+rrSession+`", "requested_at": 1790000000, "reason": "`) + strings.Repeat("x", 9000) + `"}`

	good := w.file("good.json", req(`"`+rrSession+`", "reason": "max age", "plugin": "restart", "requested_at": 1790000000.5}`))
	link := filepath.Join(w.scratch, "link.json")

	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(w.scratch, "dir.json")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ name, path, out string }{
		{"a well-formed fresh request yields the session id", good, rrSession},
		{"an upper-case uuid is accepted", w.file("upper.json", req(`"`+upper+`", "requested_at": 1790000000}`)), upper},
		{"malformed JSON is refused", w.file("notjson.json", "not json at all"), ""},
		{"a non-object is refused", w.file("array.json", `["`+rrSession+`"]`), ""},
		{"an empty file is refused", w.file("empty.json", ""), ""},
		{"a missing session id is refused", w.file("nosid.json", `{"requested_at": 1790000000}`), ""},
		{
			"a session id shaped like an option is refused",
			w.file("badsid.json", req(`"--dangerously-skip-permissions", "requested_at": 1790000000}`)), "",
		},
		{"a session id with trailing text is refused", w.file("badsid2.json", req(`"`+rrSession+`; id", "requested_at": 1790000000}`)), ""},
		{"a session id with a trailing newline is refused", w.file("badsid3.json", req(`"`+rrSession+`\n", "requested_at": 1790000000}`)), ""},
		{"a non-string session id is refused", w.file("numsid.json", req(`12345, "requested_at": 1790000000}`)), ""},
		{"a stale request is refused", w.file("stale.json", req(`"`+rrSession+`", "requested_at": 1789990000}`)), ""},
		{"a request from the future is refused", w.file("future.json", req(`"`+rrSession+`", "requested_at": 1790009999}`)), ""},
		{"a missing timestamp is refused", w.file("notime.json", req(`"`+rrSession+`"}`)), ""},
		{"a string timestamp is refused", w.file("strtime.json", req(`"`+rrSession+`", "requested_at": "1790000000"}`)), ""},
		{"an oversize file is refused", w.file("big.json", big), ""},
		{"a symlink is refused", link, ""},
		{"a directory is refused", dir, ""},
	} {
		got := w.run(body, []string{"ERRF=" + errFile}, c.path)
		wantRC := "1"

		if c.out != "" {
			wantRC = "0"
		}

		if !strings.HasPrefix(got.stdout, "rc="+wantRC+" out="+c.out+" err=") {
			t.Errorf("%s: %q", c.name, got.stdout)
		}

		if wantRC == "1" && !strings.HasSuffix(got.stdout, "err=yes") {
			t.Errorf("%s: a refusal says why on stderr: %q", c.name, got.stdout)
		}
	}

	got := w.run(body, []string{"ERRF=" + errFile}, filepath.Join(w.scratch, "absent.json"))
	if !strings.HasPrefix(got.stdout, "rc=2 out= ") {
		t.Errorf("no file is status 2, not an error: %q", got.stdout)
	}

	got = w.run(body, []string{"ERRF=" + errFile}, "")
	if !strings.HasPrefix(got.stdout, "rc=2 out= ") {
		t.Errorf("the front's copy-out is empty when there is no file, and an empty path is no request: %q", got.stdout)
	}
}

// A reason full of control characters must not reach the terminal raw.
func TestRestartRequestReasonIsNotEchoedRaw(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	path := w.file("esc.json", `{"session_id": "`+rrSession+`", "requested_at": 1790000000, "reason": "a\u001b[31mred"}`)
	got := w.run(`ccy_restart_request_read "$1" `+rrClock+` >/dev/null`, nil, path)

	if strings.ContainsRune(got.stderr, 0x1b) || strings.ContainsRune(got.stdout, 0x1b) {
		t.Errorf("an escape character reached the terminal: stderr %q", got.stderr)
	}
}

func TestRestartBudgetStopsACrashLoop(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	hist := filepath.Join(w.scratch, "hist")
	errFile := filepath.Join(w.scratch, "budget.err")

	got := w.run(`take() { ccy_restart_budget_take "$@" 2>/dev/null; printf '%s ' "$?"; }
take "$1" 1000 3 600; take "$1" 1100 3 600; take "$1" 1200 3 600
ccy_restart_budget_take "$1" 1300 3 600 2>"$ERRF"; printf '%s ' "$?"
grep -qE '3 .*600' "$ERRF" && printf 'names-limit ' || printf 'silent '
printf 'lines=%s ' "$(wc -l <"$1")"
take "$1" 1701 3 600
`, []string{"ERRF=" + errFile}, hist)

	const want = "0 0 0 1 names-limit lines=3 0 "
	if got.stdout != want {
		t.Errorf("a window of 3 in 600s: the first three pass, the fourth is refused naming the limit and recording nothing, one more passes once the oldest ages out: %q, want %q",
			got.stdout, want)
	}

	garbage := w.file("hist2", "garbage\n")
	bad := w.run(`take() { ccy_restart_budget_take "$@" 2>/dev/null; printf '%s ' "$?"; }
take "$1" 1000 3 600; take "$2" 1000 0 600; take "$3" 1000 abc 600; take "$4" 1000 3 600
`, nil, garbage, filepath.Join(w.scratch, "hist3"), filepath.Join(w.scratch, "hist4"), filepath.Join(w.scratch, "nodir", "hist5"))

	if want := "1 1 1 1 "; bad.stdout != want {
		t.Errorf("a corrupt history, a limit of 0, a non-numeric limit and an unwritable history are each an error, never a free pass: %q, want %q",
			bad.stdout, want)
	}
}

func TestRestartRelaunchArgsKeepSettingsAndDropLaunchChoices(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	sid := rrSession
	render := `ccy_restart_relaunch_args "$@" | tr '\0' '|'`

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no args: just --resume <id>", nil, "--resume|" + sid + "|"},
		{"--continue is replaced", []string{"--continue", "--model", "opus"}, "--model|opus|--resume|" + sid + "|"},
		{"-c is replaced", []string{"-c"}, "--resume|" + sid + "|"},
		{"an old --resume <id> is replaced, id and all", []string{"--resume", rrOld}, "--resume|" + sid + "|"},
		{"-r <id> is replaced", []string{"-r", rrOld}, "--resume|" + sid + "|"},
		{"--resume=<id> is replaced", []string{"--resume=" + rrOld}, "--resume|" + sid + "|"},
		{"a bare --resume does not eat the next option", []string{"--resume", "--model", "opus"}, "--model|opus|--resume|" + sid + "|"},
		{
			"ccy options that are not launch choices are kept",
			[]string{"--supervise", "--engine", "podman", "--max-age", "3d", "-c"},
			"--supervise|--engine|podman|--max-age|3d|--resume|" + sid + "|",
		},
		{
			"launch choices are taken out (the caller supplies the ones the session ran with)",
			[]string{
				"--token", "work", "--ssh-key", "/k", "--ssh-agent", "--no-ssh", "--network", "n",
				"--no-network", "--github-443", "--supervise",
			},
			"--supervise|--resume|" + sid + "|",
		},
		{"a launch choice after -- is claude's and stays", []string{"--", "--token", "x"}, "--|--token|x|--resume|" + sid + "|"},
		{"one-shot options are dropped", []string{"--rebuild=claude", "--debug"}, "--resume|" + sid + "|"},
		{"--prompt and its text are dropped", []string{"--prompt", "do the thing"}, "--resume|" + sid + "|"},
		{"a bare opening message is dropped", []string{"fix the bug"}, "--resume|" + sid + "|"},
		{"an unknown flag's value is kept", []string{"--model", "opus"}, "--model|opus|--resume|" + sid + "|"},
		{
			"after -- everything is claude's, but resume flags are still replaced",
			[]string{"--", "--continue", "--model", "opus"},
			"--|--model|opus|--resume|" + sid + "|",
		},
		{"after -- a literal word is kept", []string{"--", "keep me"}, "--|keep me|--resume|" + sid + "|"},
		{"--session-id is dropped (it conflicts with --resume)", []string{"--session-id", rrOld}, "--resume|" + sid + "|"},
		{"an argument with a newline survives", []string{"--model", "a\nb"}, "--model|a\nb|--resume|" + sid + "|"},
	} {
		got := w.run(render, nil, append([]string{sid}, c.args...)...)
		if got.stdout != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}

	got := w.run(`out=$(ccy_restart_relaunch_args "$1" 2>/dev/null); printf 'rc=%s out=%s' "$?" "$out"`, nil, "not-a-uuid")
	if got.stdout != "rc=1 out=" {
		t.Errorf("a malformed session id is refused with no output: %q", got.stdout)
	}
}

func TestRestartChoiceArgsBecomeTheLaunchersOptions(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	body := `ccy_restart_choice_args "$@" 2>/dev/null >"$OUTF"; rc=$?
if [ "$rc" -ne 0 ]; then printf 'rc=%s' "$rc"; else tr '\0' '|' <"$OUTF"; fi
`
	env := []string{"OUTF=" + filepath.Join(w.scratch, "choices.out")}
	agent := w.sentinel

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{
			"a token, a key and a network become the launcher's options",
			[]string{"/t/work.2027-01-01.token", "0", "false", "proj-net", "/k/id"},
			"--token|/t/work.2027-01-01.token|--ssh-key|/k/id|--network|proj-net|",
		},
		{"no keys is --no-ssh, so the key picker is not offered", []string{"/t/w", "0", "false", ""}, "--token|/t/w|--no-ssh|"},
		{
			"the agent sentinel is --ssh-agent, beside a key file",
			[]string{"/t/w", "0", "false", "", agent, "/k/id"},
			"--token|/t/w|--ssh-agent|--ssh-key|/k/id|",
		},
		{"443 mode is carried", []string{"/t/w", "1", "false", ""}, "--token|/t/w|--no-ssh|--github-443|"},
		{"--no-network is carried, and outranks a network name", []string{"/t/w", "0", "true", "proj-net"}, "--token|/t/w|--no-ssh|--no-network|"},
		{
			"a value with a space or a newline survives",
			[]string{"/t/a b", "0", "false", "", "/k/x\ny"},
			"--token|/t/a b|--ssh-key|/k/x\ny|",
		},
		{"no token is refused, not relaunched into the token picker", []string{"", "0", "false", ""}, "rc=1"},
		{"a 443 state other than 0/1 is refused", []string{"/t/w", "yes", "false", ""}, "rc=1"},
		{"a no-network state other than true/false is refused", []string{"/t/w", "0", "1", ""}, "rc=1"},
		{"an empty key entry is refused", []string{"/t/w", "0", "false", "", ""}, "rc=1"},
	} {
		if got := w.run(body, env, c.args...); got.stdout != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}
}

func TestRestartMarkerIsTakenOutOfTheEnvironment(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	body := `if [ "$1" = - ]; then unset CCY_RESTART_RELAUNCH; else export CCY_RESTART_RELAUNCH="$1"; fi
rc=0
ccy_restart_marker_take 2>"$ERRF" || rc=$?
printf 'rc=%s session=%s env=%s' "$rc" "$CCY_RESTART_RELAUNCH_SESSION" "${CCY_RESTART_RELAUNCH+set}"
`
	env := []string{"ERRF=" + filepath.Join(w.scratch, "marker.err")}

	for _, c := range []struct{ name, mark, want string }{
		{"an ordinary launch has no restart session", "-", "rc=0 session= env="},
		{"a restart's session id is taken, and removed from the environment", rrSession, fmt.Sprintf("rc=0 session=%s env=", rrSession)},
		{"a mark that is not a session id is refused", "yes", "rc=1 session= env="},
	} {
		if got := w.run(body, env, c.mark); got.stdout != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}

	w.run(body, env, rrSession)

	if !strings.Contains(fileText(t, filepath.Join(w.scratch, "marker.err")), "ccy --resume "+rrSession) {
		t.Error("a restart says how to resume by hand")
	}

	got := w.run(`ccy_restart_refuse "$1" "a test reason"`, nil, rrSession)
	if !strings.Contains(got.stderr, "a test reason") || !strings.Contains(got.stderr, "ccy --resume "+rrSession) {
		t.Errorf("ccy_restart_refuse gives the reason and the manual resume: %q", got.stderr)
	}
}
