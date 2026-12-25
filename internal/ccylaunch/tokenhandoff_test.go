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

// Ports scripts/test-ccy-token-handoff.bash, first batch: the inner launcher's side of the
// hand-off (lib/token-handoff.bash). The outer launcher writes the caller's GH_TOKEN to a fresh
// 0600 file in a 0700 directory and passes only its path; the inner one takes it before anything
// else, and refuses, unread and in place, anything that is not such a file.

// handoffInner is the launcher re-run inside the session: its first line takes the export off the
// token, then the library is sourced, which is where the hand-off is taken, and what it holds is
// printed. SCRIPT_DIR is what the real launcher sets before sourcing the library.
const handoffInner = `export -n GH_TOKEN CLAUDE_CODE_OAUTH_TOKEN CLAUDE_OAUTH_TOKEN
SCRIPT_DIR=$1
source "$1/lib/token-handoff.bash" || { echo "LOAD failed"; exit 1; }
printf 'INNER GH_TOKEN=%s HANDOFF=%s CHILD=%s\n' "${GH_TOKEN-unset}" "${CCY_GH_TOKEN_HANDOFF-unset}" \
    "$(bash -c 'printf %s "${GH_TOKEN-unset}/${CCY_GH_TOKEN_HANDOFF-unset}"')"
`

// handoffGive is the outer launcher's give, its EXIT trap cleared as its exec of tmux clears it.
const handoffGive = `source "$1/lib/token-handoff.bash" && ccy_token_handoff_give && trap - EXIT && printf %s "$CCY_GH_TOKEN_HANDOFF"
`

type handoffWorld struct {
	t       *testing.T
	runtime string
	project string
	scratch string
	token   string
	lib     string
}

func newHandoffWorld(t *testing.T) *handoffWorld {
	t.Helper()

	scratch := t.TempDir()
	world := &handoffWorld{
		t: t, scratch: scratch,
		runtime: filepath.Join(scratch, "run"),
		project: filepath.Join(scratch, "project"),
		token:   fmt.Sprintf("handoff-test-token-%d-not-a-real-one", os.Getpid()),
		lib:     launcherDir(t),
	}

	for _, dir := range []string{world.runtime, world.project} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.Chmod(world.runtime, 0o700); err != nil {
		t.Fatal(err)
	}

	// Read through fileText so the Go test cache sees the library, which only a bash child sources.
	if fileText(t, filepath.Join(world.lib, "lib", "token-handoff.bash")) == "" {
		t.Fatal("lib/token-handoff.bash is empty")
	}

	return world
}

// environ is the process environment without anything the library reads, plus extra.
func (w *handoffWorld) environ(extra ...string) []string {
	drop := map[string]bool{
		"GH_TOKEN": true, "XDG_RUNTIME_DIR": true, "TMPDIR": true, "CCY_GH_TOKEN_HANDOFF": true,
		"EUID": true, "CCY_LAUNCHER_FRONT": true, "SSH_AUTH_SOCK": true,
		"CCY_UNATTENDED_LAUNCH": true, "CCY_UNATTENDED_PROBE_SECONDS": true,
	}

	var env []string

	for _, pair := range os.Environ() {
		name := strings.SplitN(pair, "=", 2)[0]
		if !drop[name] && !strings.HasPrefix(name, "STUB_") {
			env = append(env, pair)
		}
	}

	return append(env, extra...)
}

// bashIn runs script with the project as its directory and env as its whole environment.
func (w *handoffWorld) bashIn(script string, env []string, args ...string) bashResult {
	w.t.Helper()

	cmd := exec.CommandContext(w.t.Context(), "bash", append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(script)
	cmd.Dir = w.project
	cmd.Env = env

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

// take runs the inner launcher given path as its hand-off, in the given extra environment.
func (w *handoffWorld) take(path string, extra ...string) bashResult {
	w.t.Helper()

	env := w.environ(append([]string{"XDG_RUNTIME_DIR=" + w.runtime, "CCY_GH_TOKEN_HANDOFF=" + path}, extra...)...)

	return w.bashIn(handoffInner, env, w.lib)
}

// handoff makes <runtime>/ccy-gh-token.<suffix>/token with the given modes and returns its path.
func (w *handoffWorld) handoff(suffix string, dirMode, fileMode os.FileMode) string {
	w.t.Helper()

	dir := filepath.Join(w.runtime, "ccy-gh-token."+suffix)
	file := filepath.Join(dir, "token")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}

	if err := rootfs.WriteFile(file, []byte(w.token+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}

	for path, mode := range map[string]os.FileMode{file: fileMode, dir: dirMode} {
		if err := rootfs.Chmod(path, mode); err != nil {
			w.t.Fatal(err)
		}
	}

	return file
}

// plant writes a token file of the given content, mode 0600, into dir, made 0700.
func (w *handoffWorld) plant(dir, content string) string {
	w.t.Helper()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}

	file := filepath.Join(dir, "token")
	if err := rootfs.WriteFile(file, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return file
}

func (w *handoffWorld) leftInRuntime() []string {
	w.t.Helper()

	entries, err := os.ReadDir(w.runtime)
	if err != nil {
		w.t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// wantRefused checks the launch ended with an error naming the variable and the path, nothing ran
// with the token, and the file is where it was.
func (w *handoffWorld) wantRefused(what, path string, got bashResult) {
	w.t.Helper()

	if got.code != 1 {
		w.t.Errorf("%s: exit %d, want 1 (stdout %q, stderr %q)", what, got.code, got.stdout, got.stderr)
	}

	if !strings.Contains(got.stderr, "ERROR: CCY_GH_TOKEN_HANDOFF="+path) {
		w.t.Errorf("%s: no error naming CCY_GH_TOKEN_HANDOFF and %s in %q", what, path, got.stderr)
	}

	if strings.Contains(got.stdout, "INNER") {
		w.t.Errorf("%s: something ran with the token: %q", what, got.stdout)
	}

	inPlace := path
	if !filepath.IsAbs(path) {
		inPlace = filepath.Join(w.project, path)
	}

	if raw, err := rootfs.ReadFileFollowing(inPlace); err == nil || !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			w.t.Errorf("%s: the file is not readable in place: %v", what, err)
		} else if strings.TrimSpace(string(raw)) != w.token {
			w.t.Errorf("%s: the file was changed: %q", what, raw)
		}
	}
}

// What a launcher that takes a genuine hand-off holds: the token, nowhere else, and no file left.
func TestAGenuineHandoffIsTakenAndRemoved(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)
	file := w.handoff("GoodOn", 0o700, 0o600)

	got := w.take(file)
	if got.code != 0 {
		t.Fatalf("exit %d: %q", got.code, got.stderr)
	}

	want := "INNER GH_TOKEN=" + w.token + " HANDOFF=unset CHILD=unset/unset\n"
	if got.stdout != want {
		t.Fatalf("the inner launcher holds %q, want %q", got.stdout, want)
	}

	if left := w.leftInRuntime(); len(left) != 0 {
		t.Fatalf("left in the runtime directory: %v", left)
	}
}

// Only a file the outer launcher made is taken: <runtime>/ccy-gh-token.XXXXXX/token, the directory
// the user's, 0700 and no link, the file the user's, 0600, one link and no link. Anything else is
// refused loudly, unread and left where it is, and the launch ends.
func TestAHandoffItCannotTrustEndsTheLaunchUnread(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)

	outside := filepath.Join(w.scratch, "real")
	if err := rootfs.WriteFile(outside, []byte(w.token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(w.scratch, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	foreign := w.plant(filepath.Join(w.runtime, "other.abcdef"), w.token+"\n")

	elsewhere := filepath.Join(w.scratch, "elsewhere")
	w.plant(elsewhere, w.token+"\n")

	linkedDir := filepath.Join(w.runtime, "ccy-gh-token.Linked")
	if err := os.Symlink(elsewhere, linkedDir); err != nil {
		t.Fatal(err)
	}

	twoLinks := w.handoff("TwoLnk", 0o700, 0o600)
	if err := os.Link(twoLinks, filepath.Join(w.scratch, "second-link")); err != nil {
		t.Fatal(err)
	}

	w.handoff("Dotdot", 0o700, 0o600)

	otherBase := w.plant(filepath.Join(w.scratch, "other-base", "ccy-gh-token.OtherB"), w.token+"\n")

	// A relative path is resolved from the launch's directory, never from the runtime one.
	w.plant(filepath.Join(w.project, "abcdef"), w.token+"\n")
	w.plant(filepath.Join(w.project, "ccy-gh-token.Relatv"), w.token+"\n")

	// The directory's random part is six characters, not "some": a hand-off-shaped name of another length.
	w.plant(filepath.Join(w.runtime, "ccy-gh-token.Seven77"), w.token+"\n")

	for _, tc := range []struct{ what, path string }{
		{"a directory whose random part is not six characters", filepath.Join(w.runtime, "ccy-gh-token.Seven77", "token")},
		{"a file of the user's outside the pattern", outside},
		{"a symlink", link},
		{"a missing file", filepath.Join(w.scratch, "missing")},
		{"a file in a runtime subdirectory not made by ccy", foreign},
		{"a hand-off directory that is a symlink", filepath.Join(linkedDir, "token")},
		{"a hand-off file of mode 0644", w.handoff("Mode64", 0o700, 0o644)},
		{"a hand-off directory of mode 0755", w.handoff("Dir755", 0o755, 0o600)},
		{"a hand-off file with a second hard link", twoLinks},
		{"a path that climbs out with ..", w.runtime + "/ccy-gh-token.Dotdot/../ccy-gh-token.Dotdot/token"},
		{"a relative XXXXXX/token", "abcdef/token"},
		{"a relative ccy-gh-token.XXXXXX/token", "ccy-gh-token.Relatv/token"},
		{"a hand-off shaped file under a base that is no runtime or temporary directory", otherBase},
	} {
		t.Run(tc.what, func(t *testing.T) {
			w.t = t
			w.wantRefused(tc.what, tc.path, w.take(tc.path))
		})
	}

	w.t = t

	for _, kept := range []string{
		filepath.Join(elsewhere, "token"),
		filepath.Join(w.project, "abcdef", "token"),
		filepath.Join(w.project, "ccy-gh-token.Relatv", "token"),
	} {
		raw, err := rootfs.ReadFile(kept)
		if err != nil || strings.TrimSpace(string(raw)) != w.token {
			t.Errorf("%s was touched: %q, %v", kept, raw, err)
		}
	}
}

// An empty file is ccy's in shape but holds no token: refused loudly, and removed with its
// directory. A file of one newline is as empty as an empty one.
func TestAnEmptyHandoffFileEndsTheLaunchAndIsRemoved(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{"empty": "", "a newline only": "\n"} {
		t.Run(name, func(t *testing.T) {
			w := newHandoffWorld(t)
			file := w.plant(filepath.Join(w.runtime, "ccy-gh-token.Empty1"), content)

			got := w.take(file)
			if got.code != 1 {
				t.Errorf("exit %d, want 1", got.code)
			}

			if !strings.Contains(got.stderr, "ERROR: the GitHub token hand-off file "+file) ||
				!strings.Contains(got.stderr, "empty") {
				t.Errorf("no error naming %s as empty in %q", file, got.stderr)
			}

			if strings.Contains(got.stdout, "INNER") {
				t.Errorf("something ran: %q", got.stdout)
			}

			if left := w.leftInRuntime(); len(left) != 0 {
				t.Errorf("left in the runtime directory: %v", left)
			}
		})
	}
}

// The user is what id -u says, not the EUID an environment exports (bash takes EUID from it).
func TestTheUserIsWhatIdSaysNotAnExportedEUID(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)
	file := w.handoff("Forgd1", 0o700, 0o600)

	got := w.take(file, fmt.Sprintf("EUID=%d", os.Getuid()+1))
	if got.code != 0 || !strings.HasPrefix(got.stdout, "INNER GH_TOKEN="+w.token) ||
		strings.Contains(got.stderr, "CCY_GH_TOKEN_HANDOFF") {
		t.Fatalf("a genuine hand-off was not taken under a forged EUID: exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}

	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file is still there: %v", err)
	}
}

// Another user's hand-off is refused whatever EUID the environment exports. Needs root to give
// the file away, as the bash test does.
func TestAnotherUsersHandoffIsRefusedUnderAForgedEUID(t *testing.T) {
	t.Parallel()

	if os.Geteuid() != 0 {
		t.Skip("giving a file to another user needs root")
	}

	w := newHandoffWorld(t)
	file := w.handoff("Forgd2", 0o700, 0o600)

	const other = 65534
	for _, path := range []string{file, filepath.Dir(file)} {
		if err := os.Chown(path, other, other); err != nil {
			t.Fatal(err)
		}
	}

	w.wantRefused("another user's hand-off under a forged EUID", file, w.take(file, fmt.Sprintf("EUID=%d", other)))
}

// The pane's environment is the tmux server's, not the outer launcher's: a hand-off made under
// TMPDIR with no runtime directory is still taken by a launcher that has one.
func TestAHandoffMadeUnderTMPDIRIsTakenWhereARuntimeDirectoryExists(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)

	altTmp := filepath.Join(w.scratch, "alt-tmp")
	if err := os.MkdirAll(altTmp, 0o700); err != nil {
		t.Fatal(err)
	}

	given := w.bashIn(handoffGive, w.environ("TMPDIR="+altTmp, "GH_TOKEN="+w.token), w.lib)
	if given.code != 0 {
		t.Fatalf("give: exit %d: %q", given.code, given.stderr)
	}

	file := given.stdout
	if filepath.Dir(filepath.Dir(file)) != altTmp || !strings.HasPrefix(filepath.Base(filepath.Dir(file)), "ccy-gh-token.") {
		t.Fatalf("the hand-off is not in TMPDIR: %q", file)
	}

	got := w.take(file, "TMPDIR="+altTmp)
	if got.code != 0 || got.stdout != "INNER GH_TOKEN="+w.token+" HANDOFF=unset CHILD=unset/unset\n" {
		t.Fatalf("not taken: exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}

	entries, err := os.ReadDir(altTmp)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Errorf("left in TMPDIR: %d entries", len(entries))
	}
}
