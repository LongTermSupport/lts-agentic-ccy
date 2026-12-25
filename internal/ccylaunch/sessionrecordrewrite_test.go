package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports the sections of scripts/test-ccy-session-registry.bash on the rewrites a live session's
// record gets (lib/session-registry.bash): forgetting a network, the SSH key chosen at the prompt
// and how the compose services stood. A restore after a reboot has nobody at the keyboard, so a
// rewrite that loses a word, or a launch that never makes one, leaves it at a prompt.

const regKey = "/k/id_one"

// regShow prints a record as restore|compose|<arg><arg>, so an empty argument is visible.
const regShow = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
ccy_registry_read "$(ccy_registry_dir)/$2" || exit 4
printf '%s|%s|' "$REC_RESTORE" "$REC_COMPOSE"
[[ ${#REC_ARGS[@]} -eq 0 ]] || printf '<%s>' "${REC_ARGS[@]}"
`

func (r *regWorld) record(prefix, name, restore string, args ...string) {
	r.t.Helper()

	got := r.call(append([]string{"ccy_registry_write", name, r.project, "/launch/" + prefix, prefix, restore}, args...)...)
	if got.code != 0 {
		r.t.Fatalf("writing %s: %d %q", name, got.code, got.stderr)
	}
}

func (r *regWorld) wantRecord(name, want string) {
	r.t.Helper()

	got := r.run(regShow, name)
	if got.code != 0 || got.stdout != want {
		r.t.Errorf("%s is %q, want %q (code %d, stderr %q)", name, got.stdout, want, got.code, got.stderr)
	}
}

func (r *regWorld) recordPath(name string) string {
	return filepath.Join(r.state, "sessions", name)
}

func (r *regWorld) wantNoRecord(name string) {
	r.t.Helper()

	if _, err := os.Stat(r.recordPath(name)); !os.IsNotExist(err) {
		r.t.Errorf("there is a record for %s: %v", name, err)
	}
}

func (r *regWorld) breakRecord(name string) {
	r.t.Helper()

	if err := os.MkdirAll(filepath.Dir(r.recordPath(name)), 0o700); err != nil {
		r.t.Fatal(err)
	}

	if err := rootfs.WriteFile(r.recordPath(name), []byte("not a record\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func TestForgettingANetworkKeepsEveryOtherWordExactly(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{
			"a trailing empty argument survives",
			[]string{"--network", "gone", "--token", "t", "--", "--append-system-prompt", ""},
			"yes||<--token><t><--><--append-system-prompt><>",
		},
		{
			"empty arguments in the middle survive too",
			[]string{"--token", "", "--network", "gone", "--", "", "--model", "opus"},
			"yes||<--token><><--><><--model><opus>",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRegWorld(t)
			r.record("ccy", "fnet", "yes", c.args...)

			if got := r.call("ccy_registry_forget_network", r.project, "gone"); got.code != 0 {
				t.Fatalf("forget: %d %q", got.code, got.stderr)
			}

			r.wantRecord("fnet", c.want)
		})
	}
}

func TestForgettingANetworkLeavesARecordThatDoesNotNameItAlone(t *testing.T) {
	t.Parallel()

	r := newRegWorld(t)
	r.record("ccy", "fnet_none", "yes", "--token", "t", "--", "--append-system-prompt", "")

	before := fileText(t, r.recordPath("fnet_none"))

	for _, mode := range [][]string{{"--check"}, nil} {
		got := r.call(append([]string{"ccy_registry_forget_network", r.project, "gone"}, mode...)...)
		if got.code != 0 || got.stdout != "" {
			t.Errorf("forget %v: %d, said %q (stderr %q)", mode, got.code, got.stdout, got.stderr)
		}
	}

	if after := fileText(t, r.recordPath("fnet_none")); after != before {
		t.Errorf("the record changed from %q to %q", before, after)
	}
}

func TestForgettingANetworkWithCheckReportsTheRecordAndWritesNothing(t *testing.T) {
	t.Parallel()

	r := newRegWorld(t)
	r.record("ccy", "fnet_named", "yes", "--network", "gone", "--token", "t")

	before := fileText(t, r.recordPath("fnet_named"))

	got := r.call("ccy_registry_forget_network", r.project, "gone", "--check")
	if got.code != 0 || got.stdout != "fnet_named\n" {
		t.Errorf("--check: %d, said %q (stderr %q)", got.code, got.stdout, got.stderr)
	}

	if after := fileText(t, r.recordPath("fnet_named")); after != before {
		t.Errorf("--check changed the record from %q to %q", before, after)
	}
}

// regVanishing removes the record just after the real reader has read it: a session that ends
// while its record is being edited. The real reader is re-sourced under another name from its
// declare -f text, so it must stay self-contained: anything it needs from around its definition
// is not carried over.
const regVanishing = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
real=$(declare -f ccy_registry_read)
source /dev/stdin <<<"_real_ccy_registry_read${real#ccy_registry_read}"
ccy_registry_read() {
    _real_ccy_registry_read "$@" || return 1
    rm -f -- "$1"
}
ccy_registry_forget_network "$2" gone
`

// A record that is there at boot is a session the restore starts again.
func TestForgettingANetworkDoesNotWriteBackARecordThatVanishedMidEdit(t *testing.T) {
	t.Parallel()

	r := newRegWorld(t)
	r.record("ccy", "fnet_vanishing", "yes", "--network", "gone")

	got := r.run(regVanishing, r.project)
	if got.code != 0 {
		t.Errorf("a vanished record is not a failure: %d %q", got.code, got.stderr)
	}

	if strings.Contains(got.stdout, "Removed --network") {
		t.Errorf("claimed to have removed something: %q", got.stdout)
	}

	r.wantNoRecord("fnet_vanishing")
}

// A key picked at the launcher's key prompt is in no argument, so a restore of a session whose
// arguments skip Quick Launch would stop at that prompt.
func TestTheSSHKeyChosenAtThePromptGoesIntoTheRecord(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name    string
		prefix  string
		restore string
		args    []string
		want    string
		said    bool
	}{
		{"a --token record takes the key", "ccy", "yes", []string{"--token", "work"}, "yes||<--token><work><--ssh-key></k/id_one>", true},
		{
			"a --network record takes it before claude's --", "ccy", "yes",
			[]string{"--network", "n", "--", "--model", "opus"},
			"yes||<--network><n><--ssh-key></k/id_one><--><--model><opus>",
			true,
		},
		{"a --no-network record takes it and keeps its no-restore mark", "ccy", "no", []string{"--no-network"}, "no||<--no-network><--ssh-key></k/id_one>", true},
		{"a record Quick Launch replays is left alone", "ccy", "yes", nil, "yes||", false},
		{"a --token after -- is claude's word, so Quick Launch still governs", "ccy", "yes", []string{"--", "--token", "claude-word"}, "yes||<--><--token><claude-word>", false},
		{"a record that already names a key keeps its own", "ccy", "yes", []string{"--token", "t", "--ssh-key", "/k/other"}, "yes||<--token><t><--ssh-key></k/other>", false},
		{"a --no-ssh record is left alone", "ccy", "yes", []string{"--token", "t", "--no-ssh"}, "yes||<--token><t><--no-ssh>", false},
		{"a cc record is left alone: cc has no SSH key prompt", "cc", "yes", []string{"--token", "t"}, "yes||<--token><t>", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRegWorld(t)
			r.record(c.prefix, "key_rec", c.restore, c.args...)

			got := r.call("ccy_registry_record_ssh_key", "key_rec", regKey)
			if got.code != 0 {
				t.Errorf("status %d %q", got.code, got.stderr)
			}

			if c.said && !strings.Contains(got.stderr, "key_rec") {
				t.Errorf("the session is not named on stderr: %q", got.stderr)
			}

			if !c.said && got.stderr != "" {
				t.Errorf("nothing was changed, yet it said %q", got.stderr)
			}

			r.wantRecord("key_rec", c.want)
		})
	}
}

func TestHowTheComposeServicesStoodGoesIntoTheRecord(t *testing.T) {
	t.Parallel()

	r := newRegWorld(t)
	r.record("ccy", "cmp_rec", "yes", "--token", "work", "--", "--model", "opus")

	got := r.call("ccy_registry_record_compose", "cmp_rec", "running")
	if got.code != 0 || !strings.Contains(got.stderr, "cmp_rec") {
		t.Errorf("recording: %d %q", got.code, got.stderr)
	}

	r.wantRecord("cmp_rec", "yes|running|<--token><work><--><--model><opus>")

	if again := r.call("ccy_registry_record_compose", "cmp_rec", "declined"); again.code != 0 {
		t.Errorf("a later answer: %d %q", again.code, again.stderr)
	}

	r.wantRecord("cmp_rec", "yes|declined|<--token><work><--><--model><opus>")

	if bad := r.call("ccy_registry_record_compose", "cmp_rec", "maybe"); bad.code != 1 {
		t.Errorf("an outcome that is none of the three: %d %q", bad.code, bad.stderr)
	}

	r.wantRecord("cmp_rec", "yes|declined|<--token><work><--><--model><opus>")
}

// No record is a session ccy did not start, which is nothing to do. A record that cannot be read
// is a failure, never a skip.
func TestRecordingInAnAbsentOrUnreadableRecord(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ fn, value string }{
		{"ccy_registry_record_ssh_key", regKey},
		{"ccy_registry_record_compose", "started"},
	} {
		t.Run(c.fn, func(t *testing.T) {
			r := newRegWorld(t)

			if got := r.call(c.fn, "no_such_session", c.value); got.code != 0 {
				t.Errorf("no record: %d %q", got.code, got.stderr)
			}

			r.wantNoRecord("no_such_session")
			r.breakRecord("broken")

			if got := r.call(c.fn, "broken", c.value); got.code != 1 {
				t.Errorf("an unreadable record: %d %q", got.code, got.stderr)
			}
		})
	}
}

// Dropping the outcome in another rewrite would send the next restore back to the prompt.
func TestTheOtherRewritesKeepTheComposeOutcome(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name    string
		args    []string
		rewrite func(r *regWorld) bashResult
		want    string
	}{
		{
			"recording an SSH key",
			[]string{"--token", "work"},
			func(r *regWorld) bashResult { return r.call("ccy_registry_record_ssh_key", "cmp", regKey) },
			"yes|started|<--token><work><--ssh-key></k/id_one>",
		},
		{
			"forgetting a network",
			[]string{"--network", "gone", "--token", "work"},
			func(r *regWorld) bashResult { return r.call("ccy_registry_forget_network", r.project, "gone") },
			"yes|started|<--token><work>",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRegWorld(t)
			r.record("ccy", "cmp", "yes", c.args...)

			if got := r.call("ccy_registry_record_compose", "cmp", "started"); got.code != 0 {
				t.Fatalf("recording the outcome: %d %q", got.code, got.stderr)
			}

			if got := c.rewrite(r); got.code != 0 {
				t.Fatalf("the rewrite: %d %q", got.code, got.stderr)
			}

			r.wantRecord("cmp", c.want)
		})
	}
}

// The launcher cannot be run here, so these two read its source for where the calls are made.
func TestTheLauncherRecordsTheChosenKeyAndTheComposeOutcomeAfterAskingForThem(t *testing.T) {
	t.Parallel()

	launcher := launcherText(t)

	for _, c := range []struct{ name, asked, recorded string }{
		{"a key chosen at the prompt, after the menu", `discover_and_select_ssh_keys "ccy"`, "ccy_registry_record_ssh_key"},
		{"the compose outcome, after the network section", "End of network flag handling", "\nif ! ccy_compose_record_outcome; then\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := strings.Index(launcher, c.asked)
			if asked < 0 {
				t.Fatalf("the launcher no longer holds %q", c.asked)
			}

			if !strings.Contains(launcher[asked+len(c.asked):], c.recorded) {
				t.Errorf("no %q after %q", c.recorded, c.asked)
			}
		})
	}

	libs := claudeYoloFile(t, "lib", "network-management.bash")
	if n := strings.Count(libs, `ccy_registry_record_compose "$name" "$CCY_COMPOSE_OUTCOME"`); n != 1 {
		t.Errorf("the outcome is handed to this session's record %d times, want 1", n)
	}
}
