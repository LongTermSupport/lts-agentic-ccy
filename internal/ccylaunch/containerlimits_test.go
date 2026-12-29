package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// limitsWrite writes a file, and the directories above it.
func limitsWrite(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	// The unit the play installs for a machine of 64 GiB, and that machine's MemTotal.
	limitsPlaySlice = "[Unit]\nDescription=x\n\n[Slice]\nMemoryMax=49152M\nMemoryHigh=48128M\n"
	limitsGiB64     = 67108864
)

// limitsPidsScript is ccy_container_limits with CCY_PIDS_LIMIT set to $3 ($4 is "unset" to leave it
// unset): its status and the limit it settled on. It needs print_error, which common-pure.bash gives.
const limitsPidsScript = `source "$1" || exit 90
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
export XDG_CONFIG_HOME=$2
if [ "$4" = unset ]; then unset CCY_PIDS_LIMIT; else CCY_PIDS_LIMIT=$3; fi
CCY_MEMORY_MAX=4g
rc=0
ccy_container_limits || rc=$?
printf '%s %s' "$rc" "${CCY_PIDS_LIMIT:-}"
`

// limitsMemoryScript is ccy_memory_limit over a meminfo and a slice unit ($3, $4), with
// CCY_MEMORY_MAX set to $5 ($6 is "unset" to leave it unset): its status and the MiB it printed.
const limitsMemoryScript = `source "$1" || exit 90
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
if [ "$6" = unset ]; then unset CCY_MEMORY_MAX; else CCY_MEMORY_MAX=$5; fi
rc=0
out=$(ccy_memory_limit "$3" "$4") || rc=$?
printf '%s %s' "$rc" "$out"
`

// limitsSettledScript is the set ccy_container_limits fills and the cap it settled, for
// CCY_MEMORY_MAX $3, as the launcher passes it on each run.
const limitsSettledScript = `source "$1" || exit 90
print_error() { printf 'ERROR: %s\n' "$*" >&2; }
export XDG_CONFIG_HOME=$2
unset CCY_PIDS_LIMIT
CCY_MEMORY_MAX=$3
ccy_container_limits && printf '%s|%s' "${CCY_LIMIT_ARGS[*]}" "$CCY_MEMORY_MAX"
`

// limitsWorld is the library, and the slice's unit where the play installs it: an XDG_CONFIG_HOME of
// the test's own, and a HOME of its own for the case with no XDG_CONFIG_HOME.
type limitsWorld struct {
	t               *testing.T
	root            string
	lib, config     string
	home, sliceUnit string
}

type limitsResult struct {
	rc, value, stderr string
}

func newLimitsWorld(t *testing.T) *limitsWorld {
	t.Helper()

	root := t.TempDir()
	w := &limitsWorld{
		t: t, root: root, lib: filepath.Join(launcherDir(t), "lib", "container-limits.bash"),
		config: filepath.Join(root, "config"), home: filepath.Join(root, "home"),
	}
	w.sliceUnit = filepath.Join(w.config, "systemd", "user", "agents.slice")

	// The library is read here too, so the test cache sees it as an input: bash is a program the
	// cache cannot follow, and a change to the library must not replay a stale pass.
	if fileText(t, w.lib) == "" {
		t.Fatalf("%s is empty", w.lib)
	}

	limitsWrite(t, w.sliceUnit, "[Slice]\n")
	limitsWrite(t, filepath.Join(w.home, ".config", "systemd", "user", "agents.slice"), "[Slice]\n")

	return w
}

func limitsParse(t *testing.T, res bashResult) limitsResult {
	t.Helper()

	rc, value, found := strings.Cut(res.stdout, " ")
	if !found {
		t.Fatalf("the script printed no result (exit %d): %q %q", res.code, res.stdout, res.stderr)
	}

	return limitsResult{rc: rc, value: value, stderr: res.stderr}
}

// pids is ccy_container_limits with CCY_PIDS_LIMIT set to value.
func (w *limitsWorld) pids(value string) limitsResult {
	w.t.Helper()

	return limitsParse(w.t, runBash(w.t, limitsPidsScript, w.lib, w.config, value, "set"))
}

func (w *limitsWorld) pidsUnset() limitsResult {
	w.t.Helper()

	return limitsParse(w.t, runBash(w.t, limitsPidsScript, w.lib, w.config, "", "unset"))
}

// memoryAt is ccy_memory_limit over the files named, with CCY_MEMORY_MAX set to override.
func (w *limitsWorld) memoryAt(meminfo, slice, override string, overridden bool) limitsResult {
	w.t.Helper()

	mode := "unset"
	if overridden {
		mode = "set"
	}

	return limitsParse(w.t, runBash(w.t, limitsMemoryScript, w.lib, "", meminfo, slice, override, mode))
}

// memory is ccy_memory_limit over a fake /proc/meminfo with that MemTotal and a slice unit holding
// the text.
func (w *limitsWorld) memory(totalKiB int, slice, override string, overridden bool) limitsResult {
	w.t.Helper()

	meminfo := filepath.Join(w.root, "meminfo")
	unit := filepath.Join(w.root, "slice")

	limitsWrite(w.t, meminfo, "MemFree:  123 kB\nMemTotal:       "+strconv.Itoa(totalKiB)+" kB\nSwapTotal: 0 kB\n")
	limitsWrite(w.t, unit, slice)

	return w.memoryAt(meminfo, unit, override, overridden)
}

func (w *limitsWorld) settled(override string) (output string, res bashResult) {
	w.t.Helper()

	res = runBash(w.t, limitsSettledScript, w.lib, w.config, override)

	return res.stdout, res
}

func checkLimits(t *testing.T, label string, got limitsResult, rc, value string) {
	t.Helper()

	if got.rc != rc || got.value != value {
		t.Errorf("%s: got %q %q, want %q %q (stderr %q)", label, got.rc, got.value, rc, value, got.stderr)
	}
}

func checkLimitsSays(t *testing.T, label, stderr, pattern string) {
	t.Helper()

	if !regexp.MustCompile(pattern).MatchString(stderr) {
		t.Errorf("%s: stderr does not match %q: %s", label, pattern, stderr)
	}
}

// Each case is a way a limit could again be left to the engine (no value, a value the engine reads as
// unlimited or rejects only after the session is built), picked silently for a machine too small for
// it, or applied to something else. The pids limit stops a fork bomb inside a session; the default is
// above podman's 2048 and still a bound one stops at.
// Ports scripts/test-ccy-container-limits.bash of fedora-desktop.
func TestThePidsLimitIsTheDefaultOrAnOverrideInRange(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	checkLimits(t, "unset: the documented default", w.pidsUnset(), "0", "16384")
	checkLimits(t, "empty: the default, as for every other CCY_ setting", w.pids(""), "0", "16384")

	for _, value := range []string{"8192", "256", "32768"} {
		checkLimits(t, "a whole number in range is used as given: "+value, w.pids(value), "0", value)
	}

	bounded := runBash(t, "source \"$1\" || exit 90\n[ \"$CCY_PIDS_LIMIT_DEFAULT\" -gt 2048 ] && [ \"$CCY_PIDS_LIMIT_DEFAULT\" -le \"$CCY_PIDS_LIMIT_MAX\" ] && echo yes\n", w.lib)
	if strings.TrimSpace(bounded.stdout) != "yes" {
		t.Errorf("the default should be above podman's 2048 and within the largest allowed: %q", bounded.stdout)
	}
}

// The pids limit cannot be turned off and is refused before anything is built: 0 and -1 (no limit to
// the engine), words, units, padding, leading zeros, injection, and values outside 256 to 32768.
func TestAPidsLimitThatIsNotAWholeNumberInRangeIsRefused(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	for _, bad := range []string{
		"0", "-1", "max", "unlimited", "none", "2k", "1e4", " 4096", "4096 ", "04096", "255", "32769",
		"4194304", "99999999", "4096;id",
	} {
		if got := w.pids(bad); got.rc != "1" {
			t.Errorf("%q: not refused: %q %q", bad, got.rc, got.value)
		}
	}

	checkLimitsSays(t, "the refusal names the variable and what it takes", w.pids("nope").stderr,
		"CCY_PIDS_LIMIT=nope is not a pids limit: a whole number from 256 to 32768; it cannot be turned off")
}

// A container's default memory cap is the slice's MemoryMax, read as systemd reads it: the last
// line wins and a last line with no newline is read. A slice with no MemoryMax in the play's form
// caps nothing, so the refusal names the play.
func TestTheMemoryCapIsTheSlicesMemoryMaxAsSystemdReadsIt(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	checkLimits(t, "the play's unit on 64 GiB: its MemoryMax", w.memory(limitsGiB64, limitsPlaySlice, "", false), "0", "49152")
	checkLimits(t, "an empty override is no override", w.memory(limitsGiB64, limitsPlaySlice, "", true), "0", "49152")
	checkLimits(t, "exactly the 2 GiB floor", w.memory(4194304, "[Slice]\nMemoryMax=2048M\nMemoryHigh=1536M\n", "", false), "0", "2048")
	checkLimits(t, "the last MemoryMax wins", w.memory(limitsGiB64, "[Slice]\nMemoryMax=8192M\nMemoryMax=6144M\n", "", false), "0", "6144")
	checkLimits(t, "a last line with no newline is read", w.memory(limitsGiB64, "[Slice]\nMemoryMax=4096M", "", false), "0", "4096")

	for _, bad := range []string{
		"", "[Slice]\n", "[Slice]\nMemoryMax=infinity\n", "[Slice]\nMemoryMax=8G\n", "[Slice]\nMemoryMax=0M\n",
		"[Slice]\nMemoryMax= 4096M\n", "[Slice]\n#MemoryMax=4096M\n",
	} {
		checkLimits(t, "slice "+strconv.Quote(bad)+": no MemoryMax in the play's form, refused",
			w.memory(limitsGiB64, bad, "", false), "1", "")
	}

	checkLimitsSays(t, "the refusal names MemoryMax and the play", w.memory(limitsGiB64, "[Slice]\n", "", false).stderr,
		"agents.slice has no MemoryMax=<MiB>M line.*Deploy it with playbooks/imports/play-claude-yolo.yml")
	checkLimits(t, "an override needs no MemoryMax in the slice", w.memory(limitsGiB64, "[Slice]\n", "3g", true), "0", "3072")
}

// A slice out of bounds is never refused (issue #524): the slice still caps every container together.
// One under the floor is raised to it, one over the RAM is used as it is (a VM's RAM moves), and a
// meminfo with no MemTotal skips only the check against the RAM, with a warning.
func TestASliceOutOfBoundsIsWarnedOfNeverRefused(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	checkLimits(t, "a slice under the floor: each container capped at the floor",
		w.memory(limitsGiB64, "[Slice]\nMemoryMax=2047M\n", "", false), "0", "2048")
	checkLimits(t, "a slice over the RAM: used as it is",
		w.memory(limitsGiB64, "[Slice]\nMemoryMax=65537M\n", "", false), "0", "65537")

	checkLimitsSays(t, "the warning names the host_vars setting, the floor, the RAM and the play",
		w.memory(8388608, "[Slice]\nMemoryMax=9000M\n", "", false).stderr,
		"WARNING:.*agents.slice's MemoryMax is 9000 MiB.*from the 2048 MiB floor to this machine's 8192 MiB of RAM."+
			"*Set ccy_agents_slice_memory_max_mb in this host's host_vars.*playbooks/imports/play-claude-yolo.yml")

	unit := filepath.Join(w.root, "slice")
	limitsWrite(t, unit, "[Slice]\nMemoryMax=49152M\n")

	for _, name := range []string{"nototal", "no-such-meminfo"} {
		meminfo := filepath.Join(w.root, name)
		if name == "nototal" {
			limitsWrite(t, meminfo, "MemFree: 1 kB\n")
		}

		got := w.memoryAt(meminfo, unit, "", false)
		checkLimits(t, "a meminfo with no MemTotal ("+name+"): the slice's cap", got, "0", "49152")
		checkLimitsSays(t, "warned of ("+name+")", got.stderr, "WARNING: could not read MemTotal from "+regexp.QuoteMeta(meminfo))
	}

	checkLimits(t, "an override under the floor is still raised to it",
		w.memoryAt(filepath.Join(w.root, "nototal"), unit, "1g", true), "0", "2048")

	gone := w.memoryAt(filepath.Join(w.root, "meminfo"), filepath.Join(w.root, "no-such-unit"), "", false)
	if gone.rc != "1" {
		t.Errorf("a slice unit that cannot be read should be refused: %q %q", gone.rc, gone.value)
	}

	checkLimitsSays(t, "the refusal names the unit", gone.stderr, "could not read "+regexp.QuoteMeta(filepath.Join(w.root, "no-such-unit")))
}

// CCY_MEMORY_MAX overrides the slice's MemoryMax, as bytes or a number with k, m or g, in either
// case; one outside the bounds is warned of and never refused.
func TestAMemoryOverrideIsReadInBytesOrWithAUnit(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	for value, want := range map[string]string{
		"8g": "8192", "8G": "8192", "8192m": "8192", "8192M": "8192", "4g": "4096", "2g": "2048", "3g": "3072",
		"64g": "65536", "8388608k": "8192", "8589934592": "8192", "8589934592b": "8192", "8589935000": "8192",
		"40000m": "40000",
		// Out of bounds: raised to the floor, or used as it is over the RAM.
		"1g": "2048", "2047m": "2048", "65g": "66560", "65537m": "65537",
	} {
		checkLimits(t, "CCY_MEMORY_MAX="+value, w.memory(limitsGiB64, limitsPlaySlice, value, true), "0", want)
	}

	checkLimitsSays(t, "the warning names the variable and the RAM", w.memory(limitsGiB64, limitsPlaySlice, "65g", true).stderr,
		"WARNING:.*CCY_MEMORY_MAX=65g is 66560 MiB.*this machine.s 65536 MiB of RAM")
}

// The memory cap cannot be turned off: 0, -1 and "max", units the cap does not take, padding,
// fractions, leading zeros and signs, exponents, and a number too long to be a cap are refused, the
// refusal naming the variable, what it takes and the machine's RAM.
func TestAMemoryOverrideThatIsNotACapIsRefused(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	for _, bad := range []string{
		"0", "-1", "max", "00", "1t", "8 g", " 8g", "8g ", "8gb", "8.5g", "08g", "+8g", "1e10", "9999999999999g", "8gi",
	} {
		checkLimits(t, "CCY_MEMORY_MAX="+strconv.Quote(bad)+" refused", w.memory(limitsGiB64, limitsPlaySlice, bad, true), "1", "")
	}

	checkLimitsSays(t, "the refusal names the variable, what it takes and the machine's RAM",
		w.memory(limitsGiB64, limitsPlaySlice, "max", true).stderr,
		"CCY_MEMORY_MAX=max is not a memory cap: bytes, or a number with k, m or g, from 2048m to this machine.s 65536 MiB of RAM; it cannot be turned off")
}

// Every run passes the whole set: the agents slice, the pids limit, the memory cap, and a soft
// limit 2 GiB below it, or half of it under 4 GiB. With no override the cap is the installed slice's
// MemoryMax, read where the play puts it; without the unit the launch is refused, naming the play;
// and with no XDG_CONFIG_HOME the unit is looked for under HOME/.config.
func TestTheSettledSetIsTheSlicePidsAndMemoryWithASoftLimit(t *testing.T) {
	t.Parallel()

	w := newLimitsWorld(t)

	for override, want := range map[string]string{
		"8g":    "--cgroup-parent agents.slice --pids-limit 16384 --memory 8192m --memory-reservation 6144m|8192m",
		"3000m": "--cgroup-parent agents.slice --pids-limit 16384 --memory 3000m --memory-reservation 1500m|3000m",
		"2g":    "--cgroup-parent agents.slice --pids-limit 16384 --memory 2048m --memory-reservation 1024m|2048m",
	} {
		if got, res := w.settled(override); got != want {
			t.Errorf("CCY_MEMORY_MAX=%s: got %q, want %q (stderr %q)", override, got, want, res.stderr)
		}
	}

	limitsWrite(t, w.sliceUnit, "[Slice]\nMemoryMax=3072M\nMemoryHigh=2304M\n")

	want := "--cgroup-parent agents.slice --pids-limit 16384 --memory 3072m --memory-reservation 1536m|3072m"
	if got, res := w.settled(""); got != want {
		t.Errorf("no override, the installed slice's MemoryMax: got %q, want %q (stderr %q)", got, want, res.stderr)
	}

	limitsWrite(t, w.sliceUnit, "[Slice]\n")

	missing := filepath.Join(w.root, "none")
	res := runBash(t, "source \"$1\" || exit 90\nprint_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\nCCY_MEMORY_MAX=4g XDG_CONFIG_HOME=$2 ccy_container_limits\n", w.lib, missing)

	if res.code != 1 {
		t.Errorf("no slice unit: exit %d, want 1", res.code)
	}

	checkLimitsSays(t, "no slice unit: the refusal names the play", res.stderr,
		"agents.slice is not installed \\("+regexp.QuoteMeta(filepath.Join(missing, "systemd", "user", "agents.slice"))+
			" is missing\\).*Deploy it with playbooks/imports/play-claude-yolo.yml")

	fallback := runBash(t, "source \"$1\" || exit 90\nprint_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\n"+
		"XDG_CONFIG_HOME='' HOME=$2 ccy_agents_slice_check\nprintf '%s|' \"$?\"\nXDG_CONFIG_HOME='' HOME=$3 ccy_agents_slice_check\necho \"$?\"\n",
		w.lib, w.home, filepath.Join(w.root, "no-home"))

	if strings.TrimSpace(fallback.stdout) != "0|1" {
		t.Errorf("with no XDG_CONFIG_HOME, the unit is looked for under HOME/.config: got %q", fallback.stdout)
	}
}

// The launcher lists the library, sources it as soon as it is loaded and settles the limits on the
// next line, before any container runs, and the session container's run passes the whole set; every
// container goes directly in the agents slice.
func TestTheLauncherSettlesTheLimitsBeforeAnyRunAndPassesTheSet(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	lines := strings.Split(launcher, "\n")
	count := func(match func(string) bool) int {
		n := 0

		for _, line := range lines {
			if match(line) {
				n++
			}
		}

		return n
	}
	first := func(match func(string) bool) int {
		for i, line := range lines {
			if match(line) {
				return i + 1
			}
		}

		return 0
	}

	libs := regexp.MustCompile(`^CCY_LIBS=\(.* container-limits( |\))`)
	if got := count(libs.MatchString); got != 1 {
		t.Errorf("the launcher lists the library in CCY_LIBS %d times, want 1", got)
	}

	source := func(l string) bool { return l == `source "$SCRIPT_DIR/lib/container-limits.bash"` }
	if got := count(source); got != 1 {
		t.Errorf("the launcher sources it %d times, want 1", got)
	}

	settle := func(l string) bool { return l == "ccy_container_limits || exit 1" }
	run := regexp.MustCompile(`(container_cmd|ccy_agent_container) run `)
	src, set, firstRun := first(source), first(settle), first(run.MatchString)

	if src == 0 || set != src+1 || set > firstRun {
		t.Errorf("the limits must be settled on the line after the library is loaded and above every engine run: source %d, settle %d, first run %d",
			src, set, firstRun)
	}

	passes := func(l string) bool {
		return strings.Contains(l, `ccy_agent_container run $DOCKER_FLAGS --rm "${CCY_LIMIT_ARGS[@]}" \`)
	}
	if got := count(passes); got != 1 {
		t.Errorf("the session container's run passes the whole set %d times, want 1", got)
	}

	library, err := os.ReadFile(filepath.Join(launcherDir(t), "lib", "container-limits.bash"))
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Count(string(library), `CCY_LIMIT_ARGS+=(--cgroup-parent "$CCY_AGENTS_SLICE"`); got != 1 {
		t.Errorf("the launcher puts every container directly in agents.slice, %d times in the library, want 1", got)
	}
}
