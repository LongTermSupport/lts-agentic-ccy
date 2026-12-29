package ccylaunch

// Ports scripts/test-ccy-launch-args-capture.bash of fedora-desktop: cc and ccy_tmux_insulate keep
// every argument their builders print (#322). Both capture the launch arguments with $(...), which
// drops trailing newlines, so a capture that is not guarded loses an empty LAST argument
// (cc -p ""), and one that does not tell "no output" from "one empty line" turns no arguments into
// one empty argument. A builder that fails must still stop the launch.
//
// cc's own two capture lines are read out of its source and run against a stub builder, since cc
// itself runs only where it is deployed. ccy_tmux_insulate is the library's real function, run in a
// pseudo-terminal (it insulates only a terminal), with the real registry builders and the tmux
// steps stubbed to record the argv they were given.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// shownArgs is the count and each argument bracketed, so an empty one is visible.
func shownArgs(args ...string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "%d:", len(args))

	// printf '[%s]' with no arguments prints one empty pair, as the scripts' own printing does.
	if len(args) == 0 {
		b.WriteString("[]")
	}

	for _, a := range args {
		b.WriteString("[" + a + "]")
	}

	return b.String()
}

// ccCaptureDriver runs cc's capture lines (the file in $1) with the rest as cc's argv, then prints
// the CC_ARGS they built. The builder they call is whatever is first on PATH.
const ccCaptureDriver = `capture="$1"
shift
source "$capture"
printf '%d:' "${#CC_ARGS[@]}"
printf '[%s]' "${CC_ARGS[@]}"
`

const echoingBuilder = "#!/bin/sh\n[ \"$#\" -eq 0 ] || printf \"%s\\n\" \"$@\"\n"

const failingBuilder = "#!/bin/sh\necho a\nexit 3\n"

var ccCaptureLine = regexp.MustCompile(`^(CC_ARGS_TEXT=|mapfile .* CC_ARGS )`)

type captureWorld struct {
	t       *testing.T
	capture string
	echoing string
	failing string
}

func newCaptureWorld(t *testing.T) *captureWorld {
	t.Helper()

	var lines []string

	for _, l := range strings.Split(fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc")), "\n") {
		if ccCaptureLine.MatchString(l) {
			lines = append(lines, l)
		}
	}

	if len(lines) != 2 {
		t.Fatalf("cc must hold its two capture lines, found %d:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	root := t.TempDir()
	w := &captureWorld{t: t, capture: filepath.Join(root, "cc-capture"), echoing: filepath.Join(root, "echoing"), failing: filepath.Join(root, "failing")}

	if err := rootfs.WriteFile(w.capture, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for dir, text := range map[string]string{w.echoing: echoingBuilder, w.failing: failingBuilder} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}

		if err := rootfs.WriteFile(filepath.Join(dir, "ccy_registry_launch_args"), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// run is cc's capture lines with args as cc's argv, the builder found in dir.
func (w *captureWorld) run(dir string, args ...string) bashResult {
	w.t.Helper()

	return runLibIn(w.t, w.t.TempDir(), []string{"PATH=" + dir + ":" + os.Getenv("PATH")}, nil, ccCaptureDriver, append([]string{w.capture}, args...)...)
}

func TestCCKeepsEveryArgumentTheBuilderPrints(t *testing.T) {
	t.Parallel()

	w := newCaptureWorld(t)

	for _, c := range []struct {
		label string
		args  []string
	}{
		{"no arguments stay none", nil},
		{"one empty argument is kept", []string{""}},
		{"an empty last argument is kept", []string{"-p", ""}},
		{"two empty last arguments are kept", []string{"a", "", ""}},
		{"an empty first argument is kept", []string{"", "b"}},
		{"spaces stay in one argument", []string{"-p", "hi there"}},
	} {
		if got := w.run(w.echoing, c.args...); got.code != 0 || got.stdout != shownArgs(c.args...) {
			t.Errorf("cc: %s: want %s, got %q (status %d) %s", c.label, shownArgs(c.args...), got.stdout, got.code, got.stderr)
		}
	}
}

func TestCCStopsWhenTheBuilderFails(t *testing.T) {
	t.Parallel()

	w := newCaptureWorld(t)

	got := w.run(w.failing)
	if got.code != 1 {
		t.Errorf("a failing builder must stop cc with status 1, got %d", got.code)
	}

	if want := "cc: could not build claude's arguments.\n"; got.stderr != want {
		t.Errorf("a failing builder says so: want %q, got %q", want, got.stderr)
	}
}

// insulateDriver runs the library's real ccy_tmux_insulate for /launcher "$@", as cc does (prefix
// cc), with the session-choosing and tmux steps stubbed. It records the replay argv written to the
// registry in <out>.replay and the launch argv the session is started with in <out>.launch.
const insulateDriver = `out="$1"
lib="$2"
shift 2
unset TMUX TMUX_PANE
source "$lib/common-pure.bash"
source "$lib/session-registry.bash"
source "$lib/tmux-session.bash"
export CCY_TMUX_SESSION_PREFIX="cc"
ccy_tmux_offer() { echo "new"; }
ccy_tmux_next_name() { echo "t-1"; }
ccy_registry_write() {
    [ "$1" = --fresh ] && shift 2
    shift 5
    printf '%d:' "$#" >"$out.replay"
    printf '[%s]' "$@" >>"$out.replay"
}
ccy_tmux_start_detached() {
    shift 2
    printf '%d:' "$#" >"$out.launch"
    printf '[%s]' "$@" >>"$out.launch"
}
ccy_tmux_insulate project /launcher "$@"
`

func shellQuote(args ...string) string {
	quoted := make([]string, len(args))

	for i, a := range args {
		quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}

	return strings.Join(quoted, " ")
}

type insulateWorld struct {
	t      *testing.T
	root   string
	bin    string
	driver string
	runs   int
}

func newInsulateWorld(t *testing.T) *insulateWorld {
	t.Helper()

	if _, err := exec.LookPath("script"); err != nil {
		t.Fatalf("script (util-linux) is not installed; the insulation needs a pseudo-terminal: %v", err)
	}

	for _, f := range []string{"common-pure", "session-registry", "tmux-session"} {
		fileText(t, filepath.Join(launcherDir(t), "lib", f+".bash"))
	}

	w := &insulateWorld{t: t, root: t.TempDir()}
	w.bin = filepath.Join(w.root, "bin")
	w.driver = filepath.Join(w.root, "insulate-driver.bash")

	if err := os.MkdirAll(w.bin, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"tmux", "systemd-run", "ccy-teams"} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(w.driver, []byte(insulateDriver), 0o600); err != nil {
		t.Fatal(err)
	}

	return w
}

// run is the replay argv the insulation records, then the launch argv it starts the session with,
// for /launcher with args, run in a pseudo-terminal of its own.
func (w *insulateWorld) run(args ...string) (replay, launch string) {
	w.t.Helper()

	w.runs++
	dir := filepath.Join(w.root, fmt.Sprintf("run-%d", w.runs))

	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	out := filepath.Join(dir, "out")
	command := shellQuote(append([]string{"bash", w.driver, out, filepath.Join(launcherDir(w.t), "lib")}, args...)...)

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "script", "-qec", command, filepath.Join(dir, "terminal"))
	cmd.Dir = dir
	cmd.Env = append(inherited(), "PATH="+w.bin+":"+os.Getenv("PATH"))

	var terminal bytes.Buffer

	cmd.Stdout, cmd.Stderr = &terminal, &terminal

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("script did not run: %v", err)
		}
	}

	replay, launch = w.read(out+".replay"), w.read(out+".launch")
	if replay == "" || launch == "" {
		w.t.Fatalf("the insulate driver recorded nothing; its terminal:\n%s", terminal.String())
	}

	return replay, launch
}

func (w *insulateWorld) read(path string) string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}

	if err != nil {
		w.t.Fatal(err)
	}

	return string(raw)
}

func TestInsulateKeepsEveryArgumentTheBuildersPrint(t *testing.T) {
	t.Parallel()

	w := newInsulateWorld(t)

	// The replay keeps flags and their values and drops bare words before "--" (prefix cc).
	for _, c := range []struct {
		label  string
		args   []string
		replay []string
		launch []string
	}{
		{"no arguments stay none", nil, nil, []string{"/launcher"}},
		{"an empty last argument is kept", []string{"-p", ""}, []string{"-p", ""}, []string{"/launcher", "-p", ""}},
		{"an empty first argument is kept", []string{"", "b"}, nil, []string{"/launcher", "", "b"}},
		{"an empty argument after -- is kept", []string{"--", ""}, []string{"--", ""}, []string{"/launcher", "--", ""}},
		{"a -- of the user's is kept once", []string{"-m", "x", "--", "a"}, []string{"-m", "x", "--", "a"}, []string{"/launcher", "-m", "x", "--", "a"}},
	} {
		replay, launch := w.run(c.args...)
		if replay != shownArgs(c.replay...) || launch != shownArgs(c.launch...) {
			t.Errorf("insulate: %s:\nwant %s | %s\ngot  %s | %s", c.label, shownArgs(c.replay...), shownArgs(c.launch...), replay, launch)
		}
	}
}
