package ccylaunch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-ssh-handling.bash, batch 2b: ccy_askpass_passphrase_supply and its
// discard (lib/ssh-handling.bash). An ordinary launch asks the user's SSH_ASKPASS once for ONE
// encrypted key file and hands the answer on through an owner-only file, never argv or the
// environment; every other shape leaves the ordinary prompting alone.

// sshSupplyCall runs the supply as the launcher does, with a terminal that the test decides.
const sshSupplyCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
shift
cd "$SUPPLY_RUN" || exit 92
XDG_RUNTIME_DIR=$SUPPLY_RUN
RESTORE_SSH_PASSPHRASE_FILE=$SUPPLY_PRESET
SSH_KEYS=("$@")
if [ -n "$SUPPLY_ASKPASS" ]; then SSH_ASKPASS=$SUPPLY_ASKPASS; else unset SSH_ASKPASS; fi
if [ -n "$SUPPLY_FILTER_KEY" ]; then CCY_AGENT_FILTER_KEYS=("$SUPPLY_FILTER_KEY"); fi
ccy_has_terminal() { [ "$SUPPLY_TERMINAL" = true ]; }
ccy_askpass_passphrase_supply >"$SUPPLY_RUN/supply.out" 2>&1
rc=$?
printf 'rc=%s\nfile=%s\n' "$rc" "${RESTORE_SSH_PASSPHRASE_FILE:+set}"
if [ -n "$RESTORE_SSH_PASSPHRASE_FILE" ] && [ -f "$RESTORE_SSH_PASSPHRASE_FILE" ]; then
    printf 'mode=%s\ncontent=%s\n' "$(stat -c %a -- "$RESTORE_SSH_PASSPHRASE_FILE")" "$(cat -- "$RESTORE_SSH_PASSPHRASE_FILE")"
fi
printf 'left=%s\n' "$(find "$SUPPLY_RUN" -name 'ccy-pp.*' | wc -l)"
if [ -n "$SUPPLY_REPOINT" ]; then RESTORE_SSH_PASSPHRASE_FILE=$SUPPLY_REPOINT; fi
ccy_askpass_passphrase_discard
printf 'discarded=%s\nafter=%s\n' "$?" "${RESTORE_SSH_PASSPHRASE_FILE:+set}"
printf 'left-after=%s\n' "$(find "$SUPPLY_RUN" -name 'ccy-pp.*' | wc -l)"
`

type askpassWorld struct {
	*sshWorld
	phrase, locked, plain string
	wordy                 string
	ok, none, empty       string
	notExec               string
	prompts               string
	run                   string
}

func newAskpassWorld(t *testing.T) *askpassWorld {
	t.Helper()

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Fatalf("ssh-keygen is required for this test: %v", err)
	}

	a := &askpassWorld{sshWorld: newSSHWorld(t)}
	a.phrase = fmt.Sprintf("fixture-passphrase-%d", os.Getpid())
	a.run = filepath.Join(a.scratch, "supply-run")
	a.prompts = filepath.Join(a.scratch, "askpass.prompts")

	dir := filepath.Join(a.scratch, "supply-keys")

	for _, d := range []string{a.run, dir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	a.plain = makeKeyPair(t, dir, "plain")
	a.locked = filepath.Join(dir, "locked")
	a.wordy = filepath.Join(dir, "wordy")

	// ssh-keygen -y prints the key's comment, so this one's success output holds the word the
	// "is it encrypted" test looks for: only the probe's own success tells it apart.
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "fixture passphrase-free", "-f", a.wordy).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", a.phrase, "-C", "fixture-locked", "-f", a.locked).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	a.ok, a.none, a.empty = filepath.Join(a.scratch, "askpass-ok"), filepath.Join(a.scratch, "askpass-none"), filepath.Join(a.scratch, "askpass-empty")
	a.notExec = filepath.Join(a.scratch, "not-a-program")

	for path, body := range map[string]string{
		a.ok:   fmt.Sprintf("#!/bin/sh\nprintf '%%s req=%%s\\n' \"$1\" \"$SSH_ASKPASS_REQUIRE\" >> %q\nprintf '%%s\\n' %q\n", a.prompts, a.phrase),
		a.none: "#!/bin/sh\nexit 1\n", a.empty: "#!/bin/sh\nexit 0\n",
	} {
		if err := rootfs.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(a.notExec, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return a
}

type supplyCase struct {
	name     string
	askpass  string
	terminal string
	keys     []string
	preset   string
	headless string
	filter   string
	asked    bool // the helper is asked
	supplied bool // an answer is supplied
	outSays  string
	repoint  string // the variable names this file by the time the answer is discarded
	agentKey bool   // a locked key file sits where the literal name ssh-agent resolves
}

// afterDiscard is what the variable holds once the answer is discarded: cleared, unless it named
// another file by then.
func (c supplyCase) afterDiscard() string {
	if c.repoint != "" {
		return "after=set"
	}

	return "after="
}

func (a *askpassWorld) path(name string) string {
	switch name {
	case "locked":
		return a.locked
	case "plain":
		return a.plain
	case "wordy":
		return a.wordy
	case "missing":
		return filepath.Join(a.scratch, "no-such-key")
	case "ok":
		return a.ok
	case "none":
		return a.none
	case "empty":
		return a.empty
	case "notexec":
		return a.notExec
	}

	return name
}

func TestTheAskpassSupply(t *testing.T) {
	t.Parallel()

	a := newAskpassWorld(t)

	for _, c := range []supplyCase{
		{
			name: "one encrypted key and a helper that answers", askpass: "ok", terminal: "true", keys: []string{"locked"},
			supplied: true, outSays: "no prompt, here or in the container",
		},
		{name: "a key with no passphrase is not asked about", askpass: "ok", terminal: "true", keys: []string{"plain"}},
		{name: "two selected keys: one answer cannot be assumed to fit both", askpass: "ok", terminal: "true", keys: []string{"locked", "plain"}},
		{name: "the forwarded agent is never asked about", askpass: "ok", terminal: "true", keys: []string{"ssh-agent"}, agentKey: true},
		{name: "a key that opens with no passphrase is not asked about, whatever its comment says", askpass: "ok", terminal: "true", keys: []string{"wordy"}},
		{
			name: "discarding leaves a file the variable names that is not the supplied one", askpass: "ok", terminal: "true", keys: []string{"locked"},
			supplied: true, repoint: "/another/file",
		},
		{name: "no terminal: the helper is not asked", askpass: "ok", terminal: "false", keys: []string{"locked"}},
		{name: "a headless launch: the helper is not asked", askpass: "ok", terminal: "true", headless: "true", keys: []string{"locked"}},
		{name: "an answer already supplied is not asked for again", askpass: "ok", terminal: "true", keys: []string{"locked"}, preset: "/already/supplied"},
		{name: "no SSH_ASKPASS: ordinary prompting", terminal: "true", keys: []string{"locked"}},
		{name: "SSH_ASKPASS naming a file that is not executable: nothing supplied", askpass: "notexec", terminal: "true", keys: []string{"locked"}},
		{
			name: "a helper that gives no answer: a note, no file left behind", askpass: "none", terminal: "true",
			keys: []string{"locked"}, asked: true, outSays: "gave no passphrase",
		},
		{
			name: "a helper that exits clean with an empty answer is no answer either", askpass: "empty", terminal: "true",
			keys: []string{"locked"}, asked: true, outSays: "gave no passphrase",
		},
		{name: "a missing key file is not mistaken for an encrypted one", askpass: "ok", terminal: "true", keys: []string{"missing"}},
		{name: "a key forwarded through the one-key agent is not asked about", askpass: "ok", terminal: "true", keys: []string{"locked"}, filter: "locked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a.t = t
			a.check(c)
		})
	}
}

// placeAgentNamedKey copies the locked key to the literal name the launcher uses for the agent, in
// the directory the script runs from, so only the sentinel guard stands between it and the helper.
func (a *askpassWorld) placeAgentNamedKey() {
	a.t.Helper()

	body, err := rootfs.ReadFile(a.locked)
	if err != nil {
		a.t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(a.run, "ssh-agent"), body, 0o600); err != nil {
		a.t.Fatal(err)
	}
}

// asked is whether the helper was run: the fixture helper that answers logs each run, and the two
// that give no answer are asked by definition of the case.
func (a *askpassWorld) check(c supplyCase) {
	a.t.Helper()

	if err := rootfs.WriteFile(a.prompts, nil, 0o600); err != nil {
		a.t.Fatal(err)
	}

	keys := make([]string, 0, len(c.keys))
	for _, k := range c.keys {
		keys = append(keys, a.path(k))
	}

	if c.agentKey {
		a.placeAgentNamedKey()
	}

	got := a.sshWorld.run(sshSupplyCall, []string{
		"SUPPLY_REPOINT=" + c.repoint, "SUPPLY_RUN=" + a.run, "SUPPLY_PRESET=" + c.preset, "SUPPLY_ASKPASS=" + a.path(c.askpass),
		"SUPPLY_TERMINAL=" + c.terminal, "SUPPLY_FILTER_KEY=" + a.path(c.filter), "HEADLESS_MODE=" + c.headless,
	}, keys...)

	has := func(line string) bool { return strings.Contains("\n"+got.stdout, "\n"+line+"\n") }

	want := []string{"rc=0", "file=", "left=0"}

	switch {
	case c.supplied:
		want = []string{"rc=0", "file=set", "mode=600", "content=" + a.phrase, "left=1", "discarded=0", c.afterDiscard(), "left-after=0"}
	case c.preset != "":
		want = []string{"rc=0", "file=set"}
	}

	for _, line := range want {
		if !has(line) {
			a.t.Errorf("no %q in %q (stderr %q)", line, got.stdout, got.stderr)
		}
	}

	log, err := rootfs.ReadFile(a.prompts)
	if err != nil {
		a.t.Fatal(err)
	}

	if loggedAsked := len(log) > 0; loggedAsked != c.supplied && c.askpass == "ok" {
		a.t.Errorf("the helper was asked: %v, want %v (log %q)", loggedAsked, c.supplied, log)
	}

	// The prompt ends in a space, so the fixture's own separator follows it.
	if c.supplied && !strings.Contains(string(log), "Enter passphrase for "+a.locked+":  req=force") {
		a.t.Errorf("the helper was not asked ssh-add's own question in the forced mode: %q", log)
	}

	out, err := rootfs.ReadFile(filepath.Join(a.run, "supply.out"))
	if err != nil {
		a.t.Fatal(err)
	}

	if strings.Contains(string(out), a.phrase) || strings.Contains(got.stderr, a.phrase) {
		a.t.Errorf("the passphrase appears in what the launcher prints: %q", out)
	}

	// A launch the helper never entered says nothing: the ordinary prompting is untouched.
	if !c.supplied && c.outSays == "" && len(out) != 0 {
		a.t.Errorf("a case that supplies nothing and notes nothing printed %q", out)
	}

	if c.outSays != "" && !strings.Contains(string(out), c.outSays) {
		a.t.Errorf("the launcher never says %q: %q", c.outSays, out)
	}
}
