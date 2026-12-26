package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-network-disconnect.bash, the container side: `ccy --disconnect` detaches
// a network from the project's running containers through disconnect_from_network
// (lib/network-management.bash), and clears what would bring it back on a later launch. The
// engine is a stub on PATH that answers from files and logs every call; the Quick Launch front is
// a stub too (its own tests are in launchconfig_test.go).

// disconnectEngine is the stub engine. ps lists the names in $STUB_STATE/ps; container inspect
// prints the networks in $STUB_STATE/nets-<name>; network disconnect logs the call and fails when
// $STUB_STATE/disconnect.fail exists. Every call is appended to $STUB_STATE/calls.
const disconnectEngine = `#!/usr/bin/env bash
echo "$*" >>"$STUB_STATE/calls"
case "$1 $2" in
    "ps --format")
        if [ -e "$STUB_STATE/ps.fail" ]; then echo "engine: cannot list" >&2; exit 125; fi
        cat "$STUB_STATE/ps" ;;
    "container inspect")
        case "$*" in
            *NetworkMode*) cat "$STUB_STATE/mode-$3" ;;
            *) cat "$STUB_STATE/nets-$3" ;;
        esac ;;
    "network disconnect")
        if [ -e "$STUB_STATE/disconnect.fail" ]; then echo "engine: refused $3 $4" >&2; exit 125; fi ;;
    "network ls")
        if [ -e "$STUB_STATE/netls.fail" ]; then echo "engine: cannot list networks" >&2; exit 125; fi
        cat "$STUB_STATE/networks" ;;
esac
`

// disconnectFront is the Quick Launch front: --launch-network prints the network the config names.
const disconnectFront = `#!/usr/bin/env bash
if [ "${3:-}" = --forget ]; then
    echo "$*" >>"$STUB_STATE/forgot"
    [ ! -e "$STUB_STATE/forget.say" ] || cat "$STUB_STATE/forget.say"
    [ ! -e "$STUB_STATE/forget.fail" ] || exit 1
    exit 0
fi
cat "$STUB_STATE/quicklaunch" 2>/dev/null
exit 0
`

// disconnectCall runs disconnect_from_network in a project of its own. $2 is the stub state
// directory, $3 the project directory, $4 the saved default ("" for none), $5 the network named
// ("" for the picker), and the rest the containers, each "<suffix>=<net> <net>" under the project's
// own container name. It prints the return code, the engine's calls and the saved default.
const disconnectCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
source "$1/lib/network-policy.bash" || exit 92
source "$1/lib/network-management.bash" || exit 93
container_cmd() { podman "$@"; }
CONTAINER_ENGINE=podman
SCRIPT_DIR=$2/front
export STUB_STATE=$2
if [ -e "$2/tty" ]; then export CCY_TTY=$2/tty; else export CCY_TTY=$2/no-such-terminal; fi
mkdir -p "$3" && cd "$3" || exit 94
project=$(get_project_name)
state=$2
: >"$state/ps"
shift 3
saved=$1; wanted=$2; shift 2
[ -z "$saved" ] || save_network_preference "$saved"
for spec in "$@"; do
    name="${project}${spec%%=*}"
    echo "$name" >>"$state/ps"
    nets=${spec#*=}
    mode=bridge
    case "$nets" in *@*) mode=${nets#*@}; nets=${nets%@*} ;; esac
    echo "$nets" >"$STUB_STATE/nets-$name"
    echo "$mode" >"$STUB_STATE/mode-$name"
done
reg=$(ccy_registry_dir)
if [ -e "$state/records" ]; then
    while IFS=$'\t' read -r rname rdir rprefix rargs; do
        [ "$rdir" != . ] || rdir=$PWD
        read -r -a rwords <<<"$rargs"
        ccy_registry_write "$rname" "$rdir" /launcher "$rprefix" yes "${rwords[@]}" || exit 95
    done <"$state/records"
fi
if [ -e "$state/bad-record" ]; then mkdir -p "$reg" && printf 'garbage\n' >"$reg/zz-bad"; fi
: >"$STUB_STATE/calls" >"$state/forgot"
if [ "${STUB_VERB:-disconnect}" = connect ]; then
    connect_to_network "$wanted" _yolo ccy <"$state/answers"
else
    disconnect_from_network "$wanted" _yolo ccy <"$state/answers"
fi
rc=$?
printf 'rc=%s\n' "$rc"
printf 'calls=[%s]\n' "$(grep -v -E '^(ps|container inspect)' "$STUB_STATE/calls" | tr '\n' '|')"
printf 'saved=[%s]\n' "$(load_network_preference || echo none)"
printf 'forgot=[%s]\n' "$(tr '\n' '|' <"$state/forgot")"
for f in "$reg"/*; do
    [ -e "$f" ] || continue
    if ccy_registry_read "$f" 2>/dev/null; then printf 'record %s=[%s]\n' "$REC_NAME" "${REC_ARGS[*]}"; fi
done
`

type disconnectWorld struct {
	*sshWorld
	state   string
	project string
	verb    string // "connect", or "disconnect" when empty
}

func newDisconnectWorld(t *testing.T) *disconnectWorld {
	t.Helper()

	w := &disconnectWorld{sshWorld: newSSHWorld(t)}
	w.state = filepath.Join(w.scratch, "engine-state")
	w.project = filepath.Join(w.scratch, "projects", "project-A")

	if err := os.MkdirAll(filepath.Join(w.state, "front"), 0o700); err != nil {
		t.Fatal(err)
	}

	for path, body := range map[string]string{
		filepath.Join(w.bin, "podman"):                 disconnectEngine,
		filepath.Join(w.state, "front", "claude-yolo"): disconnectFront,
	} {
		if err := rootfs.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// disconnect runs the call; saved is the saved default, wanted the network named, and containers
// the "<suffix>=<nets>" specs. Nobody answers the picker.
func (w *disconnectWorld) disconnect(saved, wanted string, containers ...string) bashResult {
	w.t.Helper()

	return w.disconnectAnswered("", saved, wanted, containers...)
}

// disconnectAnswered is disconnect with the picker's answers, one per line, on its stdin.
func (w *disconnectWorld) disconnectAnswered(answers, saved, wanted string, containers ...string) bashResult {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.state, "answers"), []byte(answers), 0o600); err != nil {
		w.t.Fatal(err)
	}

	words := append([]string{w.state, w.project, saved, wanted}, containers...)

	return w.run(disconnectCall, []string{"STUB_VERB=" + w.verb}, words...)
}

func TestDisconnectDetachesTheNamedNetworkFromEveryContainerThatHasIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		saved       string
		wanted      string
		containers  []string
		disconnects int
		want        []string
	}{
		{
			"a named attached network is detached once and the default naming it is cleared",
			"net-A", "net-A",
			[]string{"_yolo=net-A bridge"},
			1,
			[]string{"rc=0\n", "Disconnected", "Cleared the saved default network: net-A", "saved=[none]"},
		},
		{
			"another network saved as the default stays, and the output names it",
			"net-B", "net-A",
			[]string{"_yolo=net-A bridge"},
			1,
			[]string{"rc=0\n", "The saved default network stays: net-B (it is not net-A)", "saved=[net-B]"},
		},
		{
			"with no saved default the detach still happens and the output says there is none",
			"", "net-A",
			[]string{"_yolo=net-A bridge"},
			1,
			[]string{"rc=0\n", "No saved default network for this project"},
		},
		{
			"every container on the network is detached",
			"net-A", "net-A",
			[]string{"_yolo=net-A bridge", "_yolo-2=net-A bridge"},
			2,
			[]string{"rc=0\n"},
		},
		{
			"a container not on the network is left alone",
			"net-A", "net-A",
			[]string{"_yolo=net-A bridge", "_yolo-2=bridge"},
			1,
			[]string{"rc=0\n"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newDisconnectWorld(t)

			res := w.disconnect(tc.saved, tc.wanted, tc.containers...)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, nil)

			if got := strings.Count(res.stdout, "network disconnect net-A "); got != tc.disconnects {
				t.Errorf("the engine was asked to detach %d times, want %d: %s", got, tc.disconnects, res.stdout)
			}
		})
	}
}

// disconnectCase is one run of disconnect_from_network and what it must say and do.
type disconnectCase struct {
	name        string
	marker      string
	tty         *string  // the terminal's answers; nil is no terminal at all
	networks    string   // the engine's network list, one per line
	quick       string   // the network the Quick Launch config names
	records     []string // restore records: "name<TAB>dir<TAB>prefix<TAB>args", dir "." for this project
	badRecord   bool     // a restore record that cannot be read sits in the registry
	forgetSays  string   // what the Quick Launch front prints when asked to forget
	verb        string   // "connect", or "disconnect" when empty
	answers     string
	saved       string
	wanted      string
	containers  []string
	disconnects int
	want        []string
	wantNot     []string
}

// terminal says what the terminal answers when the saved default is asked about.
func terminal(answers string) *string { return &answers }

// stage lays down the marker file that makes the engine fail and the terminal's answers.
func (w *disconnectWorld) stage(tc disconnectCase) {
	w.t.Helper()

	files := map[string]string{}
	if tc.marker != "" {
		files[tc.marker] = ""
	}

	if tc.tty != nil {
		files["tty"] = *tc.tty
	}

	files["networks"] = tc.networks

	if tc.quick != "" {
		files["quicklaunch"] = tc.quick + "\n"
	}

	if len(tc.records) > 0 {
		files["records"] = strings.Join(tc.records, "\n") + "\n"
	}

	if tc.forgetSays != "" {
		files["forget.say"] = tc.forgetSays + "\n"
	}

	if tc.badRecord {
		files["bad-record"] = ""
	}

	for name, body := range files {
		if err := rootfs.WriteFile(filepath.Join(w.state, name), []byte(body), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
}

func runDisconnectCases(t *testing.T, cases []disconnectCase) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newDisconnectWorld(t)
			w.verb = tc.verb
			w.stage(tc)

			res := w.disconnectAnswered(tc.answers, tc.saved, tc.wanted, tc.containers...)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, tc.wantNot)

			if got := strings.Count(res.stdout, "network disconnect "); got != tc.disconnects {
				t.Errorf("the engine was asked to detach %d times, want %d: %s", got, tc.disconnects, res.stdout)
			}
		})
	}
}

func TestDisconnectRefusesWhatItMustAndLeavesTheSavedDefaultAlone(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:  "a named network the container is not on is refused and the attached ones are listed",
			saved: "net-B", wanted: "net-A", containers: []string{"_yolo=net-C bridge"},
			want: []string{"rc=1\n", "net-A is not attached to any running container", "Attached: net-C bridge", "saved=[net-B]"},
		},
		{
			name:   "an engine that refuses the disconnect fails and does not clear the saved default",
			marker: "disconnect.fail", saved: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			want: []string{"rc=1\n", "refused to disconnect", "engine: refused net-A", "saved=[net-A]"},
		},
		{
			name:  "a container on no project network has nothing to pick and exits 0",
			saved: "", wanted: "", containers: []string{"_yolo=bridge"},
			want: []string{"rc=0\n", "on no project network to disconnect", "No saved default network"},
		},
		{
			name:  "no running container and nothing saved is refused and says so",
			saved: "", wanted: "net-A",
			want: []string{"rc=1\n", "No running containers found for project"},
		},
		{
			name:   "an engine that cannot list the containers fails and changes nothing",
			marker: "ps.fail", saved: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge"},
			want: []string{"rc=1\n", "could not list the running containers", "saved=[net-A]"},
		},
	})
}

func TestDisconnectNeverDetachesAContainersLastNetwork(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:  "a last network is refused, the engine is untouched and the saved default naming it is still cleared",
			saved: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A"},
			want: []string{"rc=1\n", "it is the only network of", "--no-network", "saved=[none]"},
		},
		{
			name:  "a last network with another default saved keeps that default",
			saved: "net-B", wanted: "net-A", containers: []string{"_yolo=net-A"},
			want: []string{"rc=1\n", "it is the only network of", "saved=[net-B]"},
		},
		{
			name:  "one of several containers that would be stranded stops them all",
			saved: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge", "_yolo-2=net-A"},
			want: []string{"rc=1\n", "it is the only network of"},
		},
		{
			name:    "a last network chosen from the picker is refused too",
			answers: "1\n", saved: "", wanted: "", containers: []string{"_yolo=net-A"},
			want: []string{"rc=1\n", "it is the only network of"},
		},
	})
}

func TestDisconnectPickerAnswersAreReadStrictly(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:    "with one project network choice 1 detaches it and the engine's own default is never offered",
			answers: "1\n", saved: "", wanted: "", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			want: []string{"rc=0\n", "1) net-A", "Disconnecting"},
		},
		{
			name:    "with several networks choice 2 detaches the second",
			answers: "2\n", saved: "", wanted: "", containers: []string{"_yolo=net-A net-B bridge"}, disconnects: 1,
			want: []string{"rc=0\n", "1) net-A", "2) net-B", "network disconnect net-B"},
		},
		{
			name:    "a typo and an out-of-range number re-prompt, naming the typo, then a good choice works",
			answers: "x\n9\n1\n", saved: "", wanted: "", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			want: []string{"rc=0\n", "'x' is not a choice", "'9' is not a choice"},
		},
		{
			name:    "three bad answers give up with nothing detached",
			answers: "x\ny\nz\n", saved: "net-A", wanted: "", containers: []string{"_yolo=net-A bridge"},
			want: []string{"rc=1\n", "Giving up after 3 attempts", "saved=[net-A]"},
		},
		{
			name:    "end of input cancels with nothing detached",
			answers: "", saved: "net-A", wanted: "", containers: []string{"_yolo=net-A bridge"},
			want: []string{"rc=1\n", "Cancelled, no input", "saved=[net-A]"},
		},
	})
}

func TestDisconnectWithNoRunningContainerClearsWhatIsSavedOnlyWhenTheUserSaidSo(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:  "named, with the saved default naming it: the default is cleared and the engine is untouched",
			saved: "net-A", wanted: "net-A",
			want: []string{"rc=0\n", "No running container for project", "Cleared the saved default network: net-A", "saved=[none]"},
		},
		{
			name:  "bare: a yes on the terminal clears the default and the question names it",
			saved: "net-A", wanted: "", tty: terminal("y\n"),
			want: []string{"rc=0\n", "The saved default network is net-A: every plain launch in this project joins it", "Cleared the saved default network: net-A", "saved=[none]"},
		},
		{
			name:  "bare: a no keeps the default and fails",
			saved: "net-A", wanted: "", tty: terminal("n\n"),
			want: []string{"rc=1\n", "Kept the saved default network: net-A", "saved=[net-A]"},
		},
		{
			name:  "bare: a bare Enter keeps the default and fails",
			saved: "net-A", wanted: "", tty: terminal("\n"),
			want: []string{"rc=1\n", "Kept the saved default network: net-A", "saved=[net-A]"},
		},
		{
			name:  "bare: end of input keeps the default and fails",
			saved: "net-A", wanted: "", tty: terminal(""),
			want: []string{"rc=1\n", "No answer (end of input)", "saved=[net-A]"},
		},
		{
			name:  "bare: a typo re-prompts and a later yes clears",
			saved: "net-A", wanted: "", tty: terminal("x\ny\n"),
			want: []string{"rc=0\n", "'x' is not y or n", "Cleared the saved default network: net-A", "saved=[none]"},
		},
		{
			name:  "bare: three bad answers keep the default",
			saved: "net-A", wanted: "", tty: terminal("x\ny2\nz\n"),
			want: []string{"rc=1\n", "Giving up after 3 attempts", "saved=[net-A]"},
		},
		{
			name:  "bare, with no terminal: the default is kept and the way to clear it without being asked is named",
			saved: "net-A", wanted: "",
			want:    []string{"rc=1\n", "There is no terminal to ask on", "ccy --disconnect net-A", "saved=[net-A]"},
			wantNot: []string{"line ", "bash:"},
		},
		{
			name:  "named, and not the saved default: refused, the default kept",
			saved: "net-B", wanted: "net-A",
			want: []string{"rc=1\n", "No running containers found for project", "saved=[net-B]"},
		},
	})
}

func TestConnectSavesTheDefaultAndSaysHowToUndoItAndNeverMistakesAnEngineFailureForAMissingNetwork(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name: "a connect saves the default, says every plain launch reconnects and names the undo", verb: "connect",
			networks: "bridge\nnet-A\n", wanted: "net-A", containers: []string{"_yolo=bridge"},
			want: []string{"rc=0\n", "Connected successfully", "Saved as this project's default network: net-A", "every plain ccy launch in this project connects to it", "Undo with: ccy --disconnect net-A", "saved=[net-A]"},
		},
		{
			name: "an engine that cannot list containers fails, saves no default and connects nothing", verb: "connect",
			marker: "ps.fail", networks: "bridge\nnet-A\n", wanted: "net-A", containers: []string{"_yolo=bridge"},
			want: []string{"rc=1\n", "could not list the running containers", "saved=[none]"}, wantNot: []string{"Connecting", "Connected successfully"},
		},
		{
			name: "a named connect when the engine cannot list networks fails and does not say not found", verb: "connect",
			marker: "netls.fail", wanted: "net-A", containers: []string{"_yolo=bridge"},
			want:    []string{"rc=1\n", "could not list its networks", "saved=[none]"},
			wantNot: []string{"Network not found", "Connecting", "Connected successfully"},
		},
		{
			name: "a bare connect with a saved default, when the engine cannot list networks, does not say it no longer exists", verb: "connect",
			marker: "netls.fail", saved: "net-A", wanted: "", containers: []string{"_yolo=bridge"},
			want:    []string{"rc=1\n", "could not list its networks", "saved=[net-A]"},
			wantNot: []string{"no longer exists"},
		},
		{
			name: "a bare connect with no saved default, when the engine cannot list networks, does not say there are none", verb: "connect",
			marker: "netls.fail", wanted: "", containers: []string{"_yolo=bridge"},
			want:    []string{"rc=1\n", "could not list its networks", "saved=[none]"},
			wantNot: []string{"No user-defined networks found"},
		},
	})
}

func TestConnectNeverJoinsASessionThatWasStartedWithoutANetwork(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name: "a pasta session fails plainly, names the way out, saves nothing and connects nothing", verb: "connect",
			networks: "bridge\nnet-A\n", wanted: "net-A", containers: []string{"_yolo=bridge@pasta"},
			want:    []string{"rc=1\n", "was started without a network (pasta)", "Relaunch it with --network net-A", "saved=[none]"},
			wantNot: []string{"Connected successfully"},
		},
		{
			name: "among several containers the pasta one counts as an error and the bridge one is still connected", verb: "connect",
			networks: "bridge\nnet-A\n", wanted: "net-A", containers: []string{"_yolo=bridge@pasta", "_yolo-2=bridge"},
			want: []string{"Connected: 1", "Errors: 1", "saved=[net-A]"},
		},
	})
}

func TestDisconnectClearsTheQuickLaunchNetworkOnlyWhenItNamesTheDetachedOne(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:  "a refusal for a last network still asks Quick Launch to forget it and gives no stale default hint",
			quick: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A"},
			want:    []string{"rc=1\n", "only network of", "--forget net-A|"},
			wantNot: []string{"once no saved default"},
		},
		{
			name:   "an engine refusal leaves Quick Launch and the restore records as they were",
			marker: "disconnect.fail", quick: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A net-B"}, disconnects: 1,
			records: []string{"s1\t.\tccy\t--network net-A --token t1"},
			want:    []string{"rc=1\n", "Nothing saved for later launches was changed", "forgot=[]", "record s1=[--network net-A --token t1]"},
		},
		{
			name:  "with no container, a network only Quick Launch remembers is forgotten and the call succeeds",
			quick: "net-A", wanted: "net-A",
			want: []string{"rc=0\n", "--forget net-A|", "Nothing saved for this project names net-A now"},
		},
		{
			name:  "with no container, no name and no default, the refusal names the Quick Launch network and changes nothing",
			quick: "net-A",
			want:  []string{"rc=1\n", "The Quick Launch configuration joins net-A", "ccy --disconnect net-A", "forgot=[]"},
		},
	})
}

func TestDisconnectRemovesOnlyThePairFromThisProjectsCcyRestoreRecords(t *testing.T) {
	t.Parallel()
	const two = "net-A net-B"

	runDisconnectCases(t, []disconnectCase{
		{
			name: "a detach removes the pair from this project's record and names the record", wanted: "net-A",
			containers: []string{"_yolo=" + two}, disconnects: 1,
			records: []string{"s1\t.\tccy\t--network net-A --token t1"},
			want:    []string{"rc=0\n", "Removed --network net-A from the restore record of session s1", "record s1=[--token t1]"},
		},
		{
			name: "only the pair goes; every other flag and value stays in order", wanted: "net-A",
			containers: []string{"_yolo=" + two}, disconnects: 1,
			records: []string{"s1\t.\tccy\t--token t1 --network net-A --ssh-key k1 -c"},
			want:    []string{"record s1=[--token t1 --ssh-key k1 -c]"},
		},
		{
			name: "another network, another project, words after the double dash and a cc record are left alone", wanted: "net-A",
			containers: []string{"_yolo=" + two}, disconnects: 1,
			records: []string{
				"o1\t.\tccy\t--network net-B",
				"p2\t/elsewhere\tccy\t--network net-A",
				"d1\t.\tccy\t-- --network net-A",
				"c1\t.\tcc\t--network net-A",
			},
			want: []string{
				"record o1=[--network net-B]", "record p2=[--network net-A]",
				"record d1=[-- --network net-A]", "record c1=[--network net-A]",
			},
			wantNot: []string{"Removed --network net-A from the restore record of session o1"},
		},
		{
			name: "a last-network refusal also removes the network from the record", wanted: "net-A",
			containers: []string{"_yolo=net-A"},
			records:    []string{"s1\t.\tccy\t--network net-A --token t1"},
			want:       []string{"rc=1\n", "record s1=[--token t1]"},
		},
		{
			name: "with no container, a network only a restore record remembers is forgotten and the call succeeds", wanted: "net-A",
			records: []string{"s1\t.\tccy\t--network net-A"},
			want:    []string{"rc=0\n", "Removed --network net-A from the restore record of session s1", "record s1=[]"},
		},
	})
}

func TestDisconnectWithAnUnreadableRecordFailsNamesItAndStillFixesTheReadableOne(t *testing.T) {
	t.Parallel()
	w := newDisconnectWorld(t)
	w.stage(disconnectCase{records: []string{"s1\t.\tccy\t--network net-A --token t1"}, badRecord: true})

	res := w.disconnectAnswered("", "", "net-A", "_yolo=net-A net-B")
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout+res.stderr,
		[]string{"rc=1\n", "zz-bad", "could not be read", "record s1=[--token t1]", "may still join net-A"}, nil)
}

func TestDisconnectWithNoNameAndTheEngineUnableToListContainersFailsAndKeepsTheDefault(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{{
		name:   "a bare disconnect says the containers could not be listed and clears nothing",
		marker: "ps.fail", saved: "net-A", wanted: "", containers: []string{"_yolo=net-A bridge"},
		want: []string{"rc=1\n", "could not list the running containers", "saved=[net-A]"},
	}})
}

func TestDisconnectPassesTheQuickLaunchFrontsWordsOnAndNeverClaimsAForgetItFailed(t *testing.T) {
	t.Parallel()
	runDisconnectCases(t, []disconnectCase{
		{
			name:  "with no saved default Quick Launch is still asked to forget and the detach succeeds",
			quick: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			want: []string{"rc=0\n", "No saved default network for this project", "--forget net-A|"},
		},
		{
			name:  "what the front says about the config it removed reaches the user",
			quick: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			forgetSays: "Removed the unapproved Quick Launch config naming net-A",
			want:       []string{"rc=0\n", "Removed the unapproved Quick Launch config naming net-A"},
		},
		{
			name:   "a front that fails to forget fails the command and never says nothing names the network now",
			marker: "forget.fail", quick: "net-A", wanted: "net-A", containers: []string{"_yolo=net-A bridge"}, disconnects: 1,
			forgetSays: "line 3 of the Quick Launch config is not a LAST_NETWORK line",
			want:       []string{"rc=1\n", "line 3 of the Quick Launch config", "A later launch of this project may still join net-A"},
			wantNot:    []string{"Nothing saved for this project names net-A now"},
		},
	})
}
