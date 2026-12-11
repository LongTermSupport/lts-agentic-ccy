package ccylaunch

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-session-registry.bash, batch A: where the registry lives, the replay
// filter, the flags the launcher parses, --no-restore, the record round trip, removal and the
// trampoline (lib/session-registry.bash). Restore after a reboot reads nothing but this registry,
// so what is replayed must be what is safe to replay: `--prevent` in a record would switch ccy off
// for the project it restores.

const regCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
shift
"$@"
`

type regWorld struct {
	*handoffWorld
	state, boot string
}

func newRegWorld(t *testing.T) *regWorld {
	t.Helper()

	r := &regWorld{handoffWorld: newHandoffWorld(t)}
	r.state = filepath.Join(r.scratch, "state")
	r.boot = filepath.Join(r.scratch, "boot_id")

	if err := rootfs.WriteFile(r.boot, []byte("boot-one\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if fileText(t, filepath.Join(r.lib, "lib", "session-registry.bash")) == "" {
		t.Fatal("lib/session-registry.bash is empty")
	}

	return r
}

func (r *regWorld) run(script string, extra []string, args ...string) bashResult {
	r.t.Helper()

	env := r.environ(append([]string{
		"CCY_STATE_DIR=" + r.state, "CCY_BOOT_ID_FILE=" + r.boot,
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(r.scratch),
	}, extra...)...)

	return r.bashIn(script, env, append([]string{r.lib}, args...)...)
}

func (r *regWorld) call(args ...string) bashResult {
	r.t.Helper()

	return r.run(regCall, nil, args...)
}

// joined is a command's stdout lines as one word, as the bash suite compares lists.
func joined(out string) string {
	return strings.ReplaceAll(strings.TrimSuffix(out, "\n"), "\n", "|")
}

func TestTheRegistryLivesWhereTheEnvironmentSays(t *testing.T) {
	r := newRegWorld(t)

	// Only the environment the case names: the fallbacks are what is under test.
	where := func(env ...string) bashResult {
		return r.bashIn(`source "$1/lib/common-pure.bash" && source "$1/lib/session-registry.bash" && ccy_registry_dir
`, append([]string{"PATH=" + os.Getenv("PATH")}, env...), r.lib)
	}

	for name, c := range map[string]struct {
		env  []string
		want string
	}{
		"CCY_STATE_DIR wins":                   {[]string{"CCY_STATE_DIR=/s", "XDG_STATE_HOME=/x/state"}, "/s/sessions"},
		"XDG_STATE_HOME when it is unset":      {[]string{"XDG_STATE_HOME=/x/state"}, "/x/state/ccy/sessions"},
		"HOME when neither is set":             {[]string{"HOME=/h"}, "/h/.local/state/ccy/sessions"},
		"the state dir wins over the XDG home": {[]string{"CCY_STATE_DIR=/a", "HOME=/h"}, "/a/sessions"},
	} {
		if got := where(c.env...); strings.TrimSpace(got.stdout) != c.want || got.code != 0 {
			t.Errorf("%s: %q (code %d, stderr %q), want %q", name, got.stdout, got.code, got.stderr, c.want)
		}
	}

	// A relative state home would put the registry where the cwd of whoever launched says, and a
	// restore would read an empty directory and report success.
	if got := where("XDG_STATE_HOME=relative/state"); got.code == 0 || !strings.Contains(got.stderr+got.stdout, "XDG_STATE_HOME") {
		t.Errorf("a relative XDG_STATE_HOME must be refused by name: code %d, %q %q", got.code, got.stdout, got.stderr)
	}
}

func TestTheReplayFilterKeepsSettingsAndDropsWhatMustNotBeReplayed(t *testing.T) {
	r := newRegWorld(t)

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"settings are kept", []string{"ccy", "--token", "work", "--ssh-key", "/k/id", "--network", "net1", "--engine", "podman", "--no-ssh", "--github-443", "--no-network", "--supervise"},
			"--token|work|--ssh-key|/k/id|--network|net1|--engine|podman|--no-ssh|--github-443|--no-network|--supervise"},
		{"nothing in, nothing out", []string{"ccy"}, ""},
		{"--prevent is dropped", []string{"ccy", "--token", "work", "--prevent"}, "--token|work"},
		{"--rebuild and --rebuild=MODE are dropped", []string{"ccy", "--rebuild", "--token", "work", "--rebuild=project"}, "--token|work"},
		{"exit-without-a-session modes are dropped", []string{"ccy", "--create-token", "--list-tokens", "--custom", "--custom-docker", "--top", "--headless", "--debug", "--disable-custom-docker"}, ""},
		{"--update-token takes its value with it", []string{"ccy", "--update-token", "personal", "--token", "work"}, "--token|work"},
		{"--update-token=NAME is dropped", []string{"ccy", "--update-token=personal", "--token", "work"}, "--token|work"},
		{"--export-token takes its value with it", []string{"ccy", "--export-token", "personal", "--no-ssh"}, "--no-ssh"},
		{"--connect takes its value with it", []string{"ccy", "--connect", "backend", "--no-ssh"}, "--no-ssh"},
		{"--disconnect takes its value with it", []string{"ccy", "--disconnect", "backend", "--no-ssh"}, "--no-ssh"},
		{"a dropped flag's value is dropped even when it looks like a flag", []string{"ccy", "--prompt", "-x", "--connect", "--net", "--token", "work"}, "--token|work"},
		{"--prompt takes its text with it", []string{"ccy", "--prompt", "fix the tests", "--token", "work"}, "--token|work"},
		{"--ssh-agent is dropped: its socket is another path after a reboot", []string{"ccy", "--ssh-agent", "--token", "work"}, "--token|work"},
		{"--no-restore is dropped", []string{"ccy", "--no-restore", "--token", "work"}, "--token|work"},
		{"--compose and its value are dropped", []string{"ccy", "--compose", "start", "--token", "work"}, "--token|work"},
		{"a bare first message is dropped", []string{"ccy", "summarise the diff", "--token", "work"}, "--token|work"},
		{"a value after a claude flag is kept", []string{"ccy", "--model", "opus", "--token", "work"}, "--model|opus|--token|work"},
		{"a second bare word after that value is dropped", []string{"ccy", "--model", "opus", "and then this"}, "--model|opus"},
		{"-- and everything after it are kept verbatim", []string{"ccy", "--token", "work", "--", "--prevent", "--rebuild", "some text"}, "--token|work|--|--prevent|--rebuild|some text"},
		{"cc flags and their values pass through untouched", []string{"cc", "--model", "opus", "--prevent", "a value"}, "--model|opus|--prevent|a value"},
		{"cc: a bare first message is dropped", []string{"cc", "refactor the parser", "--model", "opus"}, "--model|opus"},
		{"cc: a bare message after -- is kept", []string{"cc", "--", "refactor the parser"}, "--|refactor the parser"},
		{"the opencode flags are kept in the replay", []string{"ccy", "--token", "work", "-oc"}, "--token|work|-oc"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.t = t

			got := r.call(append([]string{"ccy_registry_replay_args"}, c.args...)...)
			if joined(got.stdout) != c.want {
				t.Errorf("replayed %q, want %q (stderr %q)", joined(got.stdout), c.want, got.stderr)
			}
		})
	}
}

// flagsIn is the distinct, byte-ordered matches of re's first group over text.
func flagsIn(re, text string) []string {
	seen := map[string]bool{}

	var flags []string

	for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			flags = append(flags, m[1])
		}
	}

	sort.Strings(flags)

	return flags
}

// agentChoiceFlags are the flags the agent choice's `case` takes, in byte order.
func agentChoiceFlags(text string) []string {
	var flags []string

	for _, m := range regexp.MustCompile(`(?m)^    (-[^)]+)\)`).FindAllStringSubmatch(text, -1) {
		flags = append(flags, regexp.MustCompile(`-{1,2}[a-z][a-z0-9-]*`).FindAllString(m[1], -1)...)
	}

	sort.Strings(flags)

	return flags
}

// An unclassified flag falls through the filter as "kept", so a new one-shot flag would be replayed
// at every boot and nothing would say so. The flag set is DERIVED from the launcher's parse sites,
// never listed here.
func TestEveryLauncherFlagHasAReplayDecision(t *testing.T) {
	r := newRegWorld(t)
	launcher := fileText(t, filepath.Join(r.lib, "claude-yolo"))
	choice := fileText(t, filepath.Join(r.lib, "lib", "agent-choice.bash"))

	loop := flagsIn(`arg" ==? "(--[a-z0-9-]+)`, launcher)
	positional := flagsIn(`1" ==? "(-[a-z0-9-]+)`, launcher)
	choices := agentChoiceFlags(choice)
	seat := flagsIn(`Flag(?:Fresh|Rebind) += "(--[a-z]+)"`, fileText(t, filepath.Join(r.lib, "..", "..", "..", "..", "internal", "registry", "restore.go")))

	// A parse site that stopped matching would shrink the population and still pass.
	if len(loop) < 20 || len(positional) < 4 {
		t.Fatalf("found %d loop flags and %d positional flags", len(loop), len(positional))
	}

	if got := strings.Join(seat, " "); got != "--fresh --rebind" {
		t.Errorf("the seated launch's flags: %q", got)
	}

	if got := strings.Join(choices, " "); got != "--opencode -oc" {
		t.Errorf("the agent choice's flags: %q", got)
	}

	parsed := map[string]bool{}

	for _, group := range [][]string{loop, positional, choices, seat} {
		for _, f := range group {
			parsed[f] = true
		}
	}

	var all []string
	for f := range parsed {
		all = append(all, f)
	}

	sort.Strings(all)

	got := r.call(append([]string{"bash", "-c", `source "$0/lib/common-pure.bash"; source "$0/lib/session-registry.bash"
for f in "$@"; do printf 'CLASS %s %s\n' "$f" "$(ccy_registry_flag_class "$f")"; done
for g in CCY_REGISTRY_DROP_FLAGS CCY_REGISTRY_DROP_VALUE_FLAGS CCY_REGISTRY_KEEP_VALUE_FLAGS CCY_REGISTRY_KEEP_FLAGS; do
    declare -n members=$g
    for f in "${members[@]}"; do printf 'GROUP %s %s\n' "$g" "$f"; done
    unset -n members
done`, r.lib}, all...)...)

	unclassified, stale, groups := classifyFlags(got.stdout, parsed)

	if len(unclassified) > 0 {
		t.Errorf("flags the launcher parses and the registry does not classify: %v", unclassified)
	}

	if len(stale) > 0 {
		t.Errorf("flags the registry classifies and the launcher no longer parses: %v", stale)
	}

	for f, n := range groups {
		if n > 1 {
			t.Errorf("%s is classified %d times", f, n)
		}
	}
}

func classifyFlags(out string, parsed map[string]bool) ([]string, []string, map[string]int) {
	var unclassified, stale []string

	groups := map[string]int{}

	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}

		switch fields[0] {
		case "CLASS":
			if fields[2] == "unknown" {
				unclassified = append(unclassified, fields[1])
			}
		case "GROUP":
			groups[fields[2]]++

			if !parsed[fields[2]] {
				stale = append(stale, fields[2])
			}
		}
	}

	return unclassified, stale, groups
}

func TestFlagClassOfAnOddSpelling(t *testing.T) {
	r := newRegWorld(t)

	for flag, want := range map[string]string{
		"--not-a-ccy-flag":       "unknown",
		"--rebuild=project":      "drop",
		"--update-token=persona": "drop",
		"--compose":              "drop-value",
	} {
		if got := strings.TrimSpace(r.call("ccy_registry_flag_class", flag).stdout); got != want {
			t.Errorf("%s is %q, want %q", flag, got, want)
		}
	}
}

func TestNoRestoreOptsOneSessionOutAndOpencodeIsNeverRestored(t *testing.T) {
	r := newRegWorld(t)

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no flag means restore", []string{"--token", "work"}, "yes"},
		{"--no-restore means no restore", []string{"--token", "work", "--no-restore"}, "no"},
		{"--no-restore after -- is claude's problem", []string{"--token", "work", "--", "--no-restore"}, "yes"},
		{"--opencode means no restore", []string{"--token", "work", "--opencode"}, "no"},
		{"-oc means no restore", []string{"--token", "work", "-oc"}, "no"},
		{"-oc after -- is claude's word", []string{"--", "-oc"}, "yes"},
	} {
		got := r.run(`source "$1/lib/common-pure.bash"; source "$1/lib/session-registry.bash"; shift
if ccy_registry_wants_restore "$@"; then echo yes; else echo no; fi
`, nil, c.args...)
		if strings.TrimSpace(got.stdout) != c.want {
			t.Errorf("%s: %q, want %q", c.name, got.stdout, c.want)
		}
	}

	// The argv the launcher is re-executed with: the opt-out removed, nothing else touched.
	got := r.call("ccy_registry_launch_args", "--rebuild", "--no-restore", "--token", "work", "--", "--no-restore")
	if joined(got.stdout) != "--rebuild|--token|work|--|--no-restore" {
		t.Errorf("launch args %q", joined(got.stdout))
	}
}

// regRead writes a record and prints what reading it back gives.
const regWriteRead = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
shift
ccy_registry_write "$@" || exit 3
ccy_registry_read "$(ccy_registry_dir)/$1" || exit 4
printf 'NAME=%s\nDIR=%s\nLAUNCHER=%s\nPREFIX=%s\nRESTORE=%s\nARGS=%s\n' "$REC_NAME" "$REC_DIR" "$REC_LAUNCHER" "$REC_PREFIX" "$REC_RESTORE" "$(IFS='|'; printf '%s' "${REC_ARGS[*]}")"
printf 'COUNT=%s\n' "${#REC_ARGS[@]}"
`

func TestARecordIsWrittenOnStartAndReadBackWhole(t *testing.T) {
	r := newRegWorld(t)
	spaced := filepath.Join(r.scratch, "a dir with spaces")

	if err := os.MkdirAll(spaced, 0o700); err != nil {
		t.Fatal(err)
	}

	got := r.run(regWriteRead, nil, "ccy-proj", spaced, "/var/local/claude-yolo/claude-yolo", "ccy", "yes", "--token", "work", "--model", "opus")
	want := []string{
		"NAME=ccy-proj", "DIR=" + spaced, "LAUNCHER=/var/local/claude-yolo/claude-yolo", "PREFIX=ccy", "RESTORE=yes", "ARGS=--token|work|--model|opus",
	}

	for _, line := range want {
		if !strings.Contains("\n"+got.stdout, "\n"+line+"\n") {
			t.Errorf("no %q in %q (code %d, stderr %q)", line, got.stdout, got.code, got.stderr)
		}
	}

	info, err := rootfs.Stat(filepath.Join(r.state, "sessions", "ccy-proj"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the record must be private to the user: %v %v", info, err)
	}

	if two := r.run(regWriteRead, nil, "ccy-sp", spaced, "/l", "cc", "yes", "--prompt-ish", "two words here"); !strings.Contains(two.stdout, "ARGS=--prompt-ish|two words here\n") {
		t.Errorf("an argument with spaces: %q", two.stdout)
	}

	if none := r.run(regWriteRead, nil, "ccy-none", spaced, "/l", "ccy", "yes"); !strings.Contains(none.stdout, "COUNT=0\n") {
		t.Errorf("a record with no arguments reads back an empty list: %q", none.stdout)
	}

	// Overwriting is the normal case: the session name is reused after the old session ended.
	if again := r.run(regWriteRead, nil, "ccy-proj", spaced, "/l", "ccy", "no", "--token", "other"); !strings.Contains(again.stdout, "RESTORE=no\nARGS=--token|other\n") {
		t.Errorf("a rewrite replaces the record: %q", again.stdout)
	}
}

func TestARecordWithANewlineInAValueIsRefusedNotWrittenAsTwoLines(t *testing.T) {
	r := newRegWorld(t)

	got := r.run(regWriteRead, nil, "ccy-nl", r.scratch, "/l", "ccy", "yes", "--token", "a\nb")
	if got.code != 3 {
		t.Errorf("exit %d, want 3 (write refused)", got.code)
	}

	if _, err := os.Stat(filepath.Join(r.state, "sessions", "ccy-nl")); err == nil {
		t.Error("a refused write left a record behind")
	}
}

func TestAReaderRefusesWhatIsNotARecord(t *testing.T) {
	r := newRegWorld(t)
	dir := filepath.Join(r.state, "sessions")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]string{
		"junk":         "not a record\n",
		"wrong-header": "ccy-session-record 2\nname=x\ndir=/d\nlauncher=/l\nprefix=ccy\nrestore=yes\n",
		"unknown-key":  "ccy-session-record 1\nname=x\ndir=/d\nlauncher=/l\nprefix=ccy\nrestore=yes\ncolour=blue\n",
		"no-dir":       "ccy-session-record 1\nname=x\nprefix=ccy\nrestore=yes\nlauncher=/l\n",
	} {
		if err := rootfs.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}

		if got := r.call("ccy_registry_read", filepath.Join(dir, name)); got.code == 0 {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestRemovingARecordDeletesItAndAnAbsentOneIsNotAnError(t *testing.T) {
	r := newRegWorld(t)

	r.run(regWriteRead, nil, "gone", r.scratch, "/l", "ccy", "yes")

	rec := filepath.Join(r.state, "sessions", "gone")
	if _, err := os.Stat(rec); err != nil {
		t.Fatalf("no record to remove: %v", err)
	}

	if got := r.call("ccy_registry_remove", "gone"); got.code != 0 {
		t.Errorf("remove: %d %q", got.code, got.stderr)
	}

	if _, err := os.Stat(rec); err == nil {
		t.Error("remove left the record")
	}

	if got := r.call("ccy_registry_remove", "gone"); got.code != 0 {
		t.Errorf("removing an absent record failed: %d %q", got.code, got.stderr)
	}
}

// regTrampoline runs the pane's bash -c string over a record and says what it did.
const regTrampoline = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
name=$2 mode=$3
shift 3
ccy_registry_write "$name" "$PWD" /l ccy yes || exit 3
rec="$(ccy_registry_dir)/$name"
tramp="$(ccy_registry_trampoline "$rec" "$name" ccy)"
case "$mode" in
run)
    out="$(bash -c "$tramp" ccy-tmux "$@" </dev/null 2>&1)"
    rc=$?
    printf 'RC=%s\nLAST=%s\n' "$rc" "${out##*$'\n'}"
    printf 'OUTLINES=%s\n' "$(printf '%s' "$out" | grep -c .)"
    ;;
kill)
    bash -c "$tramp" ccy-tmux sleep 30 </dev/null >/dev/null 2>&1 &
    pid=$!
    for _ in $(seq 50); do pgrep -P "$pid" >/dev/null && break; sleep 0.1; done
    kill -KILL "$pid"
    wait "$pid" 2>/dev/null
    pkill -P "$pid" 2>/dev/null
    ;;
esac
if [ -f "$rec" ]; then echo RECORD=present; else echo RECORD=absent; fi
`

func TestTheTrampolineRemovesTheRecordOnExitAndKeepsItOnAKill(t *testing.T) {
	r := newRegWorld(t)

	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("pgrep is not installed")
	}

	for _, c := range []struct {
		name string
		args []string
		want []string
	}{
		{"a clean exit returns the status, prints nothing and removes the record", []string{"a-clean", "run", "true"}, []string{"RC=0", "OUTLINES=0", "RECORD=absent"}},
		{"a failing exit returns its status, holds the window and still removes the record", []string{"a-fail", "run", "sh", "-c", "exit 7"},
			[]string{"RC=7", "LAST=ccy exited with status 7. Press Enter to close this session.", "RECORD=absent"}},
		{"a KILLED trampoline leaves the record: the case restore reads", []string{"a-kill", "kill"}, []string{"RECORD=present"}},
		{"a record path with a space is removed correctly", []string{"ccy-odd name", "run", "true"}, []string{"RECORD=absent"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.t = t

			got := r.run(regTrampoline, nil, c.args...)

			for _, line := range c.want {
				if !strings.Contains("\n"+got.stdout, "\n"+line+"\n") {
					t.Errorf("no %q in %q (code %d, stderr %q)", line, got.stdout, got.code, got.stderr)
				}
			}
		})
	}
}
