package ccylaunch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// gitignoreLaunch is the launcher's own call, check_ccy_gitignore_safety || exit 1, in the project
// folder the process runs in.
const gitignoreLaunch = `source "$1" || exit 90
SCRIPT_DIR="$2"
check_ccy_gitignore_safety || exit 1
`

// ccyFolder is the folder of session data and tokens a project must never track, bar a few files.
const ccyFolder = ".claude/ccy"

// gitIn runs git in dir with no identity or signing of the host's, so a fixture commit needs
// neither.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()

	full := append([]string{
		"-C", dir, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false",
	}, args...)

	out, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// gitignoreProject is a git repository with an empty .claude/ccy/ folder.
func (w *allowedWorld) gitignoreProject(name string) string {
	w.t.Helper()

	dir := w.project(name, nil)
	gitIn(w.t, dir, "init", "-q")

	return dir
}

// ignored is whether git ignores .claude/ccy/name in dir.
func ignored(t *testing.T, dir, name string) bool {
	t.Helper()

	err := exec.CommandContext(t.Context(), "git", "-C", dir, "check-ignore", "-q", ccyFolder+"/"+name).Run()
	if err == nil {
		return true
	}

	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false
	}

	t.Fatalf("git check-ignore %s: %v", name, err)

	return false
}

func (w *allowedWorld) gitignoreVerdict(dir string) (code int, said string) {
	w.t.Helper()

	return w.launch(gitignoreLaunch, dir, false)
}

// track writes name under .claude/ccy as a placeholder and commits it, forced past the ignore
// file, as a project that already tracks it would have.
func (w *allowedWorld) track(dir, name string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(dir, ccyFolder, name), []byte("# fixture, no values\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}

	gitIn(w.t, dir, "add", "-f", ccyFolder+"/"+name)
	gitIn(w.t, dir, "commit", "-q", "-m", "track "+name)
}

// The folder holds session data and tokens, so its .gitignore ignores everything and lets through
// only what a project may track: the tracked template is let through, the untracked file beside it
// stays ignored, and a project whose .gitignore predates the template is given its exception.
func TestTheCheckWritesAnIgnoreFileThatLetsThroughOnlyWhatMayBeTracked(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	fresh := w.gitignoreProject("fresh")

	if code, said := w.gitignoreVerdict(fresh); code != 0 {
		t.Fatalf("a fresh project: exit %d: %s", code, said)
	}

	for name, want := range map[string]bool{
		"ccy.env.local.dist": false, "ccy.env.local": true, "ccy.env": false, "history.jsonl": true,
		"Dockerfile": false, "allowed-hostnames": false, "mounts": false, ".last-launch.conf": true,
	} {
		if got := ignored(t, fresh, name); got != want {
			t.Errorf("fresh project: %s ignored %v, want %v", name, got, want)
		}
	}

	old := w.gitignoreProject("old")
	if err := rootfs.WriteFile(filepath.Join(old, ccyFolder, ".gitignore"),
		[]byte("*\n!.gitignore\n!Dockerfile\n!ccy.env\n!mounts\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, said := w.gitignoreVerdict(old); code != 0 {
		t.Fatalf("an older .gitignore: exit %d: %s", code, said)
	}

	if ignored(t, old, "ccy.env.local.dist") || !ignored(t, old, "ccy.env.local") {
		t.Errorf("an older .gitignore: the template must be let through and ccy.env.local ignored")
	}
}

// What a project may track is not flagged, whatever its name's place in the list.
func TestWhatAProjectMayTrackIsNotFlagged(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)

	for _, name := range []string{
		".gitignore", "Dockerfile", "allowed-hostnames", "ccy.env", "ccy.env.local.dist", "mounts",
		"claude-supervise", "claude-supervise.py", "CLAUDE.md", "README.md",
	} {
		dir := w.gitignoreProject("safe-" + strings.ReplaceAll(name, ".", "-"))
		w.track(dir, name)

		if code, said := w.gitignoreVerdict(dir); code != 0 {
			t.Errorf("a tracked %s: exit %d: %s", name, code, said)
		}
	}
}

// Anything else tracked in the folder is session data or a secret: the launch stops, naming it.
func TestAFileOfSessionDataThatIsTrackedStopsTheLaunchNamingIt(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)

	for _, name := range []string{"ccy.env.local", "history.jsonl", ".last-launch.conf", "tokens"} {
		dir := w.gitignoreProject("tracked-" + strings.ReplaceAll(name, ".", "-"))
		w.track(dir, name)

		code, said := w.gitignoreVerdict(dir)
		listed := regexp.MustCompile(`✗\S* ` + regexp.QuoteMeta(ccyFolder+"/"+name) + `\n`)

		if code != 1 || !listed.MatchString(said) || !strings.Contains(said, "SENSITIVE FILES TRACKED") {
			t.Errorf("a tracked %s: exit %d, said %q", name, code, said)
		}
	}
}

// One tracked safe file beside a tracked session file does not make the check pass.
func TestASafeFileTrackedBesideSessionDataDoesNotHideIt(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.gitignoreProject("mixed")
	w.track(dir, "ccy.env")
	w.track(dir, "history.jsonl")

	code, said := w.gitignoreVerdict(dir)
	if code != 1 || !strings.Contains(said, "history.jsonl") || strings.Contains(said, "✗ "+ccyFolder+"/ccy.env\n") {
		t.Fatalf("exit %d, said %q", code, said)
	}
}

// The gate cannot run when git cannot be asked, and a gate that cannot run must never report a
// pass: a damaged index is a stop that names git's own words, not an all-clear.
func TestAGitThatCannotBeAskedStopsTheLaunchRatherThanPassingIt(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.gitignoreProject("damaged")
	w.track(dir, "ccy.env")

	if err := rootfs.WriteFile(filepath.Join(dir, ".git", "index"), []byte("not an index\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, said := w.gitignoreVerdict(dir)
	if code != 1 || !strings.Contains(said, "Could not check for tracked files") || !strings.Contains(said, "cannot be skipped") {
		t.Fatalf("exit %d, said %q", code, said)
	}
}

// A container can plant a link at the .gitignore to a host file: the launch stops, naming the
// file, and the host file is neither truncated nor rewritten.
func TestALinkedIgnoreFileStopsTheLaunchAndTheHostFileIsLeftAlone(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.gitignoreProject("linked")

	hostOnly := filepath.Join(w.root, "host-only")
	if err := rootfs.WriteFile(hostOnly, []byte("HOST ONLY\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(hostOnly, filepath.Join(dir, ccyFolder, ".gitignore")); err != nil {
		t.Fatal(err)
	}

	code, said := w.gitignoreVerdict(dir)
	if code != 1 || !strings.Contains(said, filepath.Join(dir, ccyFolder, ".gitignore")+" is a link") {
		t.Fatalf("exit %d, said %q", code, said)
	}

	if got, err := rootfs.ReadFile(hostOnly); err != nil || string(got) != "HOST ONLY\n" {
		t.Fatalf("the host file is now %q, err %v", got, err)
	}
}
