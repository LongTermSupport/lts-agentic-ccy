package ccylaunch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// ccy mounts the project with SELinux's shared relabel, and rootless podman relabels every entry
// under it inside its user namespace, where it may relabel only what a uid that namespace maps
// owns: one root-owned entry made podman refuse the container. workspace_relabel_preflight finds
// those entries first, explains them, prints the commands, and offers to give them to the user.
//
// No fixture is chowned: every one belongs to whoever runs the test, and the stub podman's uid map
// decides who is foreign. The stub sudo runs the fix and marks it done; the stub find then reports
// what a walk finds once the entries are the user's: nothing. A pseudo-terminal from script(1)
// answers the prompt.

const (
	stubPodman = `#!/usr/bin/env bash
# Only the two calls the preflight makes; anything else is a test defect.
printf '%s\n' "$*" >>"$STUB_PODMAN_LOG"
if [ "$*" = "info --format {{.Host.Security.Rootless}}" ]; then
    echo true
    exit 0
fi
if [ "$*" = "unshare cat /proc/self/uid_map" ]; then
    if [ -n "${STUB_MAP_WARNING:-}" ]; then
        echo "$STUB_MAP_WARNING" >&2
    fi
    if [ "${STUB_MAP_RC:-0}" -ne 0 ]; then
        echo "Error: stub podman failed" >&2
        exit "$STUB_MAP_RC"
    fi
    cat "$STUB_MAP_FILE"
    exit 0
fi
if [ "$*" = "unshare cat /proc/self/gid_map" ]; then
    cat "$STUB_GID_MAP_FILE"
    exit 0
fi
echo "stub podman: unexpected call: $*" >&2
exit 99
`
	stubDocker = `#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$STUB_PODMAN_LOG"
exit 0
`
	stubSudo = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_SUDO_LOG"
[ "${STUB_SUDO_RC:-0}" -eq 0 ] || exit "$STUB_SUDO_RC"
"$@" || exit
touch "$STUB_FIXED_MARK"
`
	stubFailingFind = "#!/usr/bin/env bash\necho \"find: stub failure\" >&2\nexit 1\n"
)

// stubFind is the real find until the stub sudo has run the fix; after it nothing is foreign any
// more, unless STUB_STILL_FOREIGN keeps the real walk, or STUB_WALK_AFTER_FIX_RC fails it. Before the
// fix, STUB_FIND_LISTING, when set, is what a walk finds, so a case can have foreign entries below a
// project that is not itself foreign without anything being chowned.
func stubFind(realFind string) string {
	return `#!/usr/bin/env bash
if [ -n "${STUB_FIND_LISTING:-}" ] && [ ! -e "$STUB_FIXED_MARK" ]; then
    printf '%s\n' "$STUB_FIND_LISTING"
    exit 0
fi
if [ -e "$STUB_FIXED_MARK" ] && [ "${STUB_STILL_FOREIGN:-0}" != 1 ]; then
    if [ "${STUB_WALK_AFTER_FIX_RC:-0}" -ne 0 ]; then
        echo "find: stub failure on the walk after the fix" >&2
        exit "$STUB_WALK_AFTER_FIX_RC"
    fi
    exit 0
fi
exec ` + realFind + ` "$@"
`
}

// relabelWorld is the stubs, the logs and the uid maps one test runs the preflight against.
type relabelWorld struct {
	t                         *testing.T
	root, stubBin, failBin    string
	me, group, other          string
	mapMine, mapForeign       string
	podmanLog, sudoLog        string
	mapFile, fixedMark, found string
}

func newRelabelWorld(t *testing.T) *relabelWorld {
	t.Helper()

	realFind, err := exec.LookPath("find")
	if err != nil {
		t.Fatalf("find is needed: %v", err)
	}

	if _, err := exec.LookPath("script"); err != nil {
		t.Fatalf("script(1) is needed to answer the prompt on a terminal: %v", err)
	}

	// The libraries are only sourced inside a bash child, which the Go test cache does not track: read
	// them here so an edit to one cannot leave a cached pass standing.
	for _, lib := range []string{"common.bash", "common-pure.bash", "unattended-stop.bash"} {
		if fileText(t, filepath.Join(launcherDir(t), "lib", lib)) == "" {
			t.Fatalf("%s is empty", lib)
		}
	}

	root := t.TempDir()
	me, group := strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid())
	other := strconv.Itoa(os.Getuid() + 7)
	w := &relabelWorld{
		t: t, root: root, stubBin: filepath.Join(root, "bin"), failBin: filepath.Join(root, "fail-bin"),
		me: me, group: group, other: other,
		mapMine:    "0 " + me + " 1\n1 200000 100",
		mapForeign: "0 " + other + " 1\n1 200000 100",
		podmanLog:  filepath.Join(root, "podman.log"),
		sudoLog:    filepath.Join(root, "sudo.log"),
		mapFile:    filepath.Join(root, "uid_map"),
		fixedMark:  filepath.Join(root, "fixed"),
		found:      realFind,
	}

	for _, dir := range []string{w.stubBin, w.failBin} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for dir, files := range map[string]map[string]string{
		w.stubBin: {"podman": stubPodman, "docker": stubDocker, "sudo": stubSudo, "find": stubFind(realFind)},
		w.failBin: {"find": stubFailingFind},
	} {
		for name, text := range files {
			if err := rootfs.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	// The preflight's predicates come from the real ccy-teams.
	build := exec.CommandContext(ctx, "go", "build", "-tags", "ccyteamstest", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(w.stubBin, "ccy-teams"), "./cmd/ccy-teams")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ccy-teams: %v\n%s", err, raw)
	}

	// The test build of ccy-teams reads the checkout it was recorded from here.
	if err := rootfs.WriteFile(filepath.Join(root, "checkout"), []byte(modroot.Dir(t)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	w.setMap(w.mapMine)
	w.setGIDMap("0 " + group + " 1\n1 200000 100")

	return w
}

func (w *relabelWorld) setGIDMap(text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.root, "gid_map"), []byte(text+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *relabelWorld) setMap(text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(w.mapFile, []byte(text+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// project is a folder of entries all this user's, named for the case.
func (w *relabelWorld) project(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, "project-"+name)
	for _, d := range []string{filepath.Join(dir, "plans", "triage-runs", "run-1"), filepath.Join(dir, "src")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			w.t.Fatal(err)
		}
	}

	for _, f := range []string{filepath.Join(dir, "src", "main.sh"), filepath.Join(dir, "plans", "triage-runs", "run-1", "log")} {
		if err := rootfs.WriteFile(f, nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	return dir
}

// resetLogs empties the logs and clears the mark the stub sudo leaves when it ran the fix.
func (w *relabelWorld) resetLogs() {
	w.t.Helper()

	for _, log := range []string{w.podmanLog, w.sudoLog} {
		if err := rootfs.WriteFile(log, nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := os.Remove(w.fixedMark); err != nil && !os.IsNotExist(err) {
		w.t.Fatal(err)
	}
}

func (w *relabelWorld) log(path string) string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}

	return string(raw)
}

// relabelCase is one run of the preflight: what is typed at the prompt, and the switches of the
// stubs and the driver, all off by default.
type relabelCase struct {
	answer         string
	endOfInput     bool   // the terminal's input ends at the question, nothing typed
	noRelabel      bool   // CCY_MOUNT_RELABEL empty: SELinux off, or a forwarded agent
	engine         string // podman unless set
	labelled       string // paths whose label already is the shared one
	extraPath      string // goes in front of the stubs
	mapRC          int
	mapWarning     string
	sudoRC         int
	stillForeign   bool
	walkAfterFixRC int
	findListing    string // what the walk finds before the fix, in place of the real find
}

const relabelDriver = `set -uo pipefail
export PATH="%[1]s%[2]s:$PATH" CCY_CONTAINER_ENGINE="%[3]s"
source "%[4]s/common.bash"
file_selinux_label() {
    case " %[5]s " in
        *" $1 "*) printf '%%s\n' "$CCY_SHARED_FILE_LABEL" ;;
        *) printf '%%s\n' "unconfined_u:object_r:user_home_t:s0" ;;
    esac
}
CCY_MOUNT_RELABEL="%[6]s"
workspace_relabel_preflight "%[7]s"
echo "rc=$?"
`

// preflightOutput is what the preflight printed on its terminal, and how it ended: "rc=<n>".
type preflightOutput struct {
	text, rc string
}

func (w *relabelWorld) env(c relabelCase) []string {
	return append(os.Environ(),
		"STUB_PODMAN_LOG="+w.podmanLog, "STUB_SUDO_LOG="+w.sudoLog, "STUB_MAP_FILE="+w.mapFile, "STUB_GID_MAP_FILE="+filepath.Join(w.root, "gid_map"),
		"CCY_TEST_CHECKOUT_FILE="+filepath.Join(w.root, "checkout"), "CCY_LIB="+filepath.Join(launcherDir(w.t), "lib"),
		"STUB_FIXED_MARK="+w.fixedMark, "STUB_MAP_RC="+strconv.Itoa(c.mapRC), "STUB_MAP_WARNING="+c.mapWarning,
		"STUB_SUDO_RC="+strconv.Itoa(c.sudoRC), "STUB_WALK_AFTER_FIX_RC="+strconv.Itoa(c.walkAfterFixRC),
		"STUB_STILL_FOREIGN="+map[bool]string{false: "0", true: "1"}[c.stillForeign], "STUB_FIND_LISTING="+c.findListing)
}

// run is workspace_relabel_preflight on dir in a fresh shell, the libraries sourced from this
// repository, on a pseudo-terminal fed the answer and Enter.
func (w *relabelWorld) run(dir string, c relabelCase) preflightOutput {
	w.t.Helper()

	engine := c.engine
	if engine == "" {
		engine = "podman"
	}

	relabel := "z"
	if c.noRelabel {
		relabel = ""
	}

	extra := ""
	if c.extraPath != "" {
		extra = c.extraPath + ":"
	}

	driver := filepath.Join(w.root, "driver.bash")
	text := fmt.Sprintf(relabelDriver, extra, w.stubBin, engine, filepath.Join(launcherDir(w.t), "lib"), c.labelled, relabel, dir)

	if err := rootfs.WriteFile(driver, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}

	typed := c.answer + "\n"
	if c.endOfInput {
		typed = ""
	}

	return w.onATerminal(driver, typed, w.env(c))
}

// onATerminal runs the driver under script(1), which gives it a terminal, and returns its output
// with the carriage returns the terminal adds taken out.
func (w *relabelWorld) onATerminal(driver, typed string, env []string) preflightOutput {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "script", "-qec", "bash "+driver, "/dev/null")
	cmd.Env = env
	cmd.Stdin = strings.NewReader(typed)

	raw, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("script(1) did not run the driver: %v\n%s", err, raw)
	}

	text := strings.ReplaceAll(string(raw), "\r", "")

	return preflightOutput{text: text, rc: lastRC(text)}
}

func (o preflightOutput) mustEnd(t *testing.T, what, rc string) {
	t.Helper()

	if o.rc != rc {
		t.Errorf("%s: ended %q, want %q; output:\n%s", what, o.rc, rc, o.text)
	}
}

func (o preflightOutput) mustSay(t *testing.T, what string, wanted ...string) {
	t.Helper()

	for _, want := range wanted {
		if !strings.Contains(o.text, want) {
			t.Errorf("%s: no %q in:\n%s", what, want, o.text)
		}
	}
}

func (o preflightOutput) mustNotSay(t *testing.T, what string, unwanted ...string) {
	t.Helper()

	for _, no := range unwanted {
		if strings.Contains(o.text, no) {
			t.Errorf("%s: %q is in:\n%s", what, no, o.text)
		}
	}
}

// foreignArgs is how the preflight's find names what is not this user's or a subordinate uid of the
// map's: the printed look and fix commands carry it.
func (w *relabelWorld) foreignArgs() string {
	return `\( \! \( -uid ` + w.other + ` -o \( -uid +199999 -uid -200100 \) \) -o \! -uid ` + w.other +
		` \! \( -gid ` + w.group + ` -o \( -gid +199999 -gid -200100 \) \) \)`
}

// podman may relabel a file it does not own only when its uid and gid are both mapped: an entry
// whose uid is a subordinate one and whose gid is not mapped blocks (issue 287).
func TestASubordinateUIDWithAnUnmappedGIDBlocks(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")

	w.resetLogs()
	w.setMap("0 " + w.other + " 1\n1 " + w.me + " 5")
	w.setGIDMap("0 " + w.other + " 1\n1 300000 5")

	got := w.run(p, relabelCase{answer: "n"})
	got.mustEnd(t, "a subordinate uid with an unmapped gid", "rc=1")
	got.mustSay(t, "a subordinate uid with an unmapped gid", "entries belong to someone else")
}

func TestAProjectTheMapCoversEntirelyStartsWithNoQuestion(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")

	w.resetLogs()
	w.setMap(w.mapMine)

	got := w.run(p, relabelCase{})
	got.mustEnd(t, "a covered project", "rc=0")

	if strings.TrimSpace(strings.ReplaceAll(got.text, "rc=0", "")) != "" {
		t.Errorf("a covered project printed %q, want nothing", got.text)
	}

	// Entries owned by a subordinate uid are relabelled by podman: no question.
	w.setMap("0 " + w.other + " 1\n1 " + w.me + " 5")
	w.run(p, relabelCase{}).mustEnd(t, "entries owned by a subordinate uid", "rc=0")
}

func TestNothingIsCheckedWhereThereIsNoRelabelOrNoPodman(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)

	w.resetLogs()
	w.run(p, relabelCase{noRelabel: true}).mustEnd(t, "no relabel (SELinux off, or a forwarded agent)", "rc=0")

	if got := w.log(w.podmanLog); got != "" {
		t.Errorf("with no relabel podman was asked: %q", got)
	}

	w.resetLogs()
	w.run(p, relabelCase{engine: "docker"}).mustEnd(t, "docker: no podman unshare to read a map from", "rc=0")

	if got := w.log(w.podmanLog); got != "" {
		t.Errorf("with docker an engine was asked: %q", got)
	}
}

func TestForeignEntriesAnsweredNoStopTheLaunchAndTheFixIsPrintedNotRun(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)

	entries := len(entriesOf(t, p))

	for name, answer := range map[string]string{"n": "n", "Enter alone": ""} {
		w.resetLogs()

		got := w.run(p, relabelCase{answer: answer})
		got.mustEnd(t, "foreign entries, "+name, "rc=1")
		got.mustSay(t, "foreign entries, "+name, registeredPrompt(t))
		got.mustNotSay(t, "foreign entries, "+name, "Answer y or n.")

		if name != "n" {
			continue
		}

		got.mustSay(t, "answered n",
			"podman cannot relabel this project",
			strconv.Itoa(entries)+" entries belong to someone else",
			"("+w.me+":"+w.group+")  "+filepath.Join(p, "plans", "triage-runs", "run-1"),
			"find "+p+" "+w.foreignArgs()+` -printf '%U:%G  %p\n'`,
			"sudo find "+p+" "+w.foreignArgs()+" -exec chown -h "+w.me+":"+w.group+" {} +",
			"Run the fix, or answer y next time")

		if log := w.log(w.sudoLog); log != "" {
			t.Errorf("sudo was run: %q", log)
		}
	}
}

func TestAnEndOfInputAtTheQuestionIsANoAndSudoIsNotRun(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)
	w.resetLogs()

	got := w.run(p, relabelCase{endOfInput: true})
	got.mustEnd(t, "the input ends at the question", "rc=1")
	got.mustSay(t, "the input ends at the question", registeredPrompt(t),
		"ccy did not start: podman cannot relabel the entries above")
	got.mustNotSay(t, "the input ends at the question", "Answer y or n.", "are now yours")

	if log := w.log(w.sudoLog); log != "" {
		t.Errorf("sudo was run: %q", log)
	}
}

func TestThreeAnswersThatAreNeitherYNorNGiveUpSayingSo(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)
	w.resetLogs()

	got := w.run(p, relabelCase{answer: "maybe\nwhat\nhuh"})
	got.mustEnd(t, "three answers that are neither", "rc=1")
	got.mustSay(t, "giving up", "Answer y or n.", "no y or n after 3 answers")
	got.mustNotSay(t, "giving up", "answered no")

	if log := w.log(w.sudoLog); log != "" {
		t.Errorf("sudo was run: %q", log)
	}
}

func TestYRunsThePrintedFixAndTheLaunchGoesOn(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)
	w.resetLogs()

	got := w.run(p, relabelCase{answer: "maybe\ny"})
	got.mustEnd(t, "a bad answer then y", "rc=0")
	got.mustSay(t, "fixed", "now yours")

	want := "find " + p + " ( ! ( -uid " + w.other + " -o ( -uid +199999 -uid -200100 ) ) -o ! -uid " + w.other +
		" ! ( -gid " + w.group + " -o ( -gid +199999 -gid -200100 ) ) ) -exec chown -h " + w.me + ":" + w.group + " {} +\n"
	if log := w.log(w.sudoLog); log != want {
		t.Errorf("sudo ran %q, want the printed fix %q", log, want)
	}
}

func TestAFixThatFailsOrDoesNotFixStopsTheLaunchSayingWhy(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)

	for name, tc := range map[string]struct {
		c       relabelCase
		said    string
		notSaid string
	}{
		"the fix fails":                 {relabelCase{answer: "y", sudoRC: 1}, "the fix failed", ""},
		"the entries are still foreign": {relabelCase{answer: "y", stillForeign: true}, "still not yours after the fix", ""},
		"the walk after the fix fails":  {relabelCase{answer: "y", walkAfterFixRC: 1}, "could not look through " + p + " again", "now yours"},
	} {
		w.resetLogs()

		got := w.run(p, tc.c)
		got.mustEnd(t, name, "rc=1")
		got.mustSay(t, name, tc.said)

		if tc.notSaid != "" {
			got.mustNotSay(t, name, tc.notSaid)
		}
	}
}

// Entries already carrying the shared label are skipped by podman in a labelled project, but in a
// project not yet labelled podman relabels every entry, so they block.
func TestEntriesAlreadyCarryingTheSharedLabelAreSkippedOnlyInALabelledProject(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)
	w.resetLogs()

	all := strings.Join(entriesOf(t, p), " ")

	w.run(p, relabelCase{labelled: all}).mustEnd(t, "labelled project, labelled entries", "rc=0")

	rest := strings.TrimPrefix(all, p+" ")
	w.run(p, relabelCase{answer: "n", labelled: rest}).mustEnd(t, "a project not yet labelled", "rc=1")
}

func TestAPodmanThatCannotReportItsMapStopsTheLaunchAndAWarningIsNotTheMap(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapMine)
	w.resetLogs()

	got := w.run(p, relabelCase{mapRC: 3})
	got.mustEnd(t, "podman cannot report its uid map", "rc=1")
	got.mustSay(t, "podman cannot report its uid map", "cannot read the uid and gid maps")

	w.resetLogs()
	w.run(p, relabelCase{mapWarning: `level=warning msg="stub warning"`}).mustEnd(t, "a warning from podman", "rc=0")
}

func TestAWalkThatFailsStopsTheLaunchRatherThanGuess(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapMine)
	w.resetLogs()

	got := w.run(p, relabelCase{extraPath: w.failBin})
	got.mustEnd(t, "the walk fails", "rc=1")
	got.mustSay(t, "the walk fails", "could not look through all of "+p)
}

// A directory this user cannot open is passed over when it is owned inside the map, and blocks, listed,
// when it is owned outside it. As root every directory opens, so the first case passes without
// reaching the skip: said, not hidden.
func TestADirectoryThisUserCannotOpenIsPassedOverOnlyWhenTheMapCoversIt(t *testing.T) {
	t.Parallel()

	if os.Getuid() == 0 {
		t.Log("running as root: the unreadable-directory cases do not exercise the skip")
	}

	w := newRelabelWorld(t)
	p := w.project("closed")
	table := filepath.Join(p, "db-data", "base", "table")

	if err := os.MkdirAll(filepath.Dir(table), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(table, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := syscall.Chmod(filepath.Join(p, "db-data"), 0); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := syscall.Chmod(filepath.Join(p, "db-data"), 0o755); err != nil {
			t.Error(err)
		}
	})

	w.resetLogs()
	w.setMap(w.mapMine)

	covered := w.run(p, relabelCase{})
	covered.mustEnd(t, "a directory owned inside the map", "rc=0")
	covered.mustNotSay(t, "a directory owned inside the map", "Permission denied")

	w.resetLogs()
	w.setMap(w.mapForeign)

	outside := w.run(p, relabelCase{answer: "n"})
	outside.mustEnd(t, "the same directory owned outside the map", "rc=1")
	outside.mustSay(t, "the same directory owned outside the map", "  "+filepath.Join(p, "db-data"))
	outside.mustNotSay(t, "the same directory owned outside the map", "Permission denied")
}

// With nobody to ask, the launch stops with the unattended status, 88, which keeps the session's
// record, and points at the printed fix: no terminal to ask on, and a --headless launch whose stdin is
// the session's input and not a person's answer.
func TestWithNobodyToAskTheLaunchStopsWithTheUnattendedStatusAndSudoIsNotRun(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("notty")
	w.setMap(w.mapForeign)

	lib := filepath.Join(launcherDir(t), "lib")

	driver := func(name, headless string) string {
		text := fmt.Sprintf(`export PATH="%s:$PATH" CCY_CONTAINER_ENGINE=podman
source "%s/common.bash"
source "%s/unattended-stop.bash"
file_selinux_label() { echo user_home_t; }
CCY_MOUNT_RELABEL=z
%s
( workspace_relabel_preflight "%s" )
echo "rc=$?"
`, w.stubBin, lib, lib, headless, p)

		path := filepath.Join(w.root, name)
		if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}

		return path
	}

	w.resetLogs()

	cmd := exec.CommandContext(t.Context(), "bash", driver("driver-notty.bash", ""))
	cmd.Env = w.env(relabelCase{})

	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the driver did not run: %v\n%s", err, raw)
	}

	noTerminal := preflightOutput{text: string(raw), rc: lastRC(string(raw))}
	noTerminal.mustEnd(t, "no terminal to ask on", "rc=88")
	noTerminal.mustSay(t, "no terminal to ask on", "no terminal to ask on")

	if log := w.log(w.sudoLog); log != "" {
		t.Errorf("with no terminal sudo was run: %q", log)
	}

	w.resetLogs()

	headless := w.onATerminal(driver("driver-headless.bash", "HEADLESS_MODE=true"), "y\n", w.env(relabelCase{}))
	headless.mustEnd(t, "--headless on a terminal", "rc=88")
	headless.mustSay(t, "--headless on a terminal", "--headless launch")

	if log := w.log(w.sudoLog); log != "" {
		t.Errorf("a --headless launch ran sudo: %q", log)
	}
}

// lastRC is the last "rc=<n>" line of text.
func lastRC(text string) string {
	rc := ""

	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "rc=") {
			rc = strings.TrimSpace(line)
		}
	}

	return rc
}

// entriesOf is dir and everything under it.
func entriesOf(t *testing.T, dir string) []string {
	t.Helper()

	var entries []string

	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		entries = append(entries, path)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return entries
}

// The launcher runs the preflight on the workspace, stops the launch when it refuses, runs it before
// the workspace mount is built, and, when a forwarded agent has disabled labelling, drops the relabel
// once the agent is known and before the preflight.
func TestTheLauncherRunsTheRelabelPreflightBeforeTheWorkspaceMountAndAfterTheAgentIsKnown(t *testing.T) {
	t.Parallel()

	lines := strings.Split(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")), "\n")

	find := func(match func(i int) bool) int {
		for i := range lines {
			if match(i) {
				return i
			}
		}

		return -1
	}

	launch := find(func(i int) bool { return strings.HasPrefix(lines[i], `workspace_relabel_preflight "$PWD"`) })
	mounts := find(func(i int) bool { return lines[i] == "DOCKER_MOUNTS=(" })
	ssh := find(func(i int) bool { return strings.HasPrefix(lines[i], `build_ssh_mounts_and_validate "ccy"`) })
	forward := find(func(i int) bool {
		return lines[i] == `if [ "${SSH_AGENT_FORWARDED:-0}" = "1" ]; then` && i+1 < len(lines) && lines[i+1] == `    CCY_MOUNT_RELABEL=""`
	})

	if launch < 0 || mounts < 0 || ssh < 0 || forward < 0 {
		t.Fatalf("lines not found: preflight %d, mounts %d, ssh %d, forwarded-agent drop %d", launch, mounts, ssh, forward)
	}

	if !strings.HasSuffix(lines[launch], "|| exit 1") {
		t.Errorf("the launch does not stop when the preflight refuses: %q", lines[launch])
	}

	if launch >= mounts {
		t.Errorf("the preflight (line %d) is not before the workspace mount is built (line %d)", launch+1, mounts+1)
	}

	if ssh >= forward || forward >= launch {
		t.Errorf("a forwarded agent drops the relabel at line %d: want it after the agent is known (%d) and before the preflight (%d)",
			forward+1, ssh+1, launch+1)
	}
}

// podman skips an entry that already carries the shared label only when the project itself does
// too, and relabels, so is blocked by, an entry that does not: both the project's label and each
// foreign entry's are judged. The walk is told what it finds, so the project is not itself foreign.
func TestTheProjectsOwnLabelAndEachEntrysLabelAreBothJudged(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapMine)

	below := filepath.Join(p, "src", "main.sh") + "\n" + filepath.Join(p, "plans", "triage-runs", "run-1", "log")
	entries := filepath.Join(p, "src", "main.sh") + " " + filepath.Join(p, "plans", "triage-runs", "run-1", "log")

	for name, tc := range map[string]struct {
		labelled string
		rc       string
	}{
		"the project and its entries carry the shared label": {p + " " + entries, "rc=0"},
		"the entries do, the project does not yet":           {entries, "rc=1"},
		"the project does, its entries do not":               {p, "rc=1"},
		"neither does":                                       {"", "rc=1"},
	} {
		w.resetLogs()
		w.run(p, relabelCase{answer: "n", labelled: tc.labelled, findListing: below}).mustEnd(t, name, tc.rc)
	}
}

// At most 20 foreign entries are named, then how many more there are.
func TestOnlyTheFirstTwentyForeignEntriesAreNamed(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapMine)
	w.resetLogs()

	var listing []string
	for i := 1; i <= 25; i++ {
		listing = append(listing, filepath.Join(p, fmt.Sprintf("entry-%02d", i)))
	}

	got := w.run(p, relabelCase{answer: "n", findListing: strings.Join(listing, "\n")})
	got.mustEnd(t, "25 foreign entries", "rc=1")
	got.mustSay(t, "25 foreign entries", "25 entries belong to someone else", listing[19], "… and 5 more")
	got.mustNotSay(t, "25 foreign entries", listing[20])
}

// registeredPrompt is the question the preflight asks, as the library registers it.
func registeredPrompt(t *testing.T) string {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")
	if fileText(t, lib) == "" {
		t.Fatalf("%s is empty", lib)
	}

	got := runBash(t, `source "$1" && printf '%s' "$CCY_PROMPT_RELABEL_FIX"`, lib)
	if got.code != 0 || got.stdout == "" {
		t.Fatalf("the registered prompt was not read: exit %d, %q", got.code, got.stderr)
	}

	return got.stdout
}

// Every spelling of yes is a yes and every spelling of no is a no, not a bad answer.
func TestEverySpellingOfYesAndNoIsAnAnswer(t *testing.T) {
	t.Parallel()

	w := newRelabelWorld(t)
	p := w.project("main")
	w.setMap(w.mapForeign)

	for _, yes := range []string{"y", "Y", "yes", "Yes", "YES"} {
		w.resetLogs()

		got := w.run(p, relabelCase{answer: yes})
		got.mustEnd(t, "answering "+yes, "rc=0")
		got.mustNotSay(t, "answering "+yes, "Answer y or n.")
	}

	for _, no := range []string{"n", "N", "no", "No", "NO"} {
		w.resetLogs()

		got := w.run(p, relabelCase{answer: no})
		got.mustEnd(t, "answering "+no, "rc=1")
		got.mustSay(t, "answering "+no, "answer y next time")
		got.mustNotSay(t, "answering "+no, "Answer y or n.")
	}
}
