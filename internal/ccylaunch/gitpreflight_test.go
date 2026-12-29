package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// preflightRun is the entrypoint's own git preflight, cut out of the real file and pointed at a
// throwaway folder in place of /workspace, run under set -e as the entrypoint runs it, then a mark
// that the entrypoint would carry on. The caller's repository cannot leak in: its git variables are
// unset and the search upward stops at the folder's parent.
func preflightRun(t *testing.T, ws string, inherited ...string) bashResult {
	t.Helper()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))
	block := between(t, entrypoint, "# >>> GIT-PREFLIGHT\n", "# <<< GIT-PREFLIGHT\n")

	script := "unset GIT_DIR GIT_WORK_TREE\nexport GIT_CEILING_DIRECTORIES=\"$1\"\n" + strings.Join(inherited, "") + "set -e\n" +
		strings.ReplaceAll(block, "/workspace", ws) + "echo after\n"

	return runBash(t, script, filepath.Dir(ws))
}

// A host git can write a repository extension an older container git refuses, and a session then
// started with no git and no hooks daemon, silently: the preflight stops it instead, saying what
// git said. Any git refuses an unknown extension under repository format version 1, so the case
// does not depend on which git runs the test.
func TestTheGitPreflightLetsTheSessionGoOnWhenGitReadsTheWorkspace(t *testing.T) {
	t.Parallel()

	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.Mkdir(ws, 0o750); err != nil {
		t.Fatal(err)
	}

	gitIn(t, ws, "init", "-q")

	got := preflightRun(t, ws)

	if got.code != 0 || got.stderr != "" {
		t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
	}

	if !regexp.MustCompile(`(?m)^after$`).MatchString(got.stdout) ||
		!regexp.MustCompile(`(?m)^✓ git version .* reads `+regexp.QuoteMeta(ws)+`$`).MatchString(got.stdout) {
		t.Fatalf("stdout %q: the entrypoint must carry on, naming the git version that read the folder", got.stdout)
	}
}

func TestTheGitPreflightStopsTheSessionOnARepositoryExtensionGitDoesNotKnow(t *testing.T) {
	t.Parallel()

	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.Mkdir(ws, 0o750); err != nil {
		t.Fatal(err)
	}

	gitIn(t, ws, "init", "-q")
	gitIn(t, ws, "config", "core.repositoryformatversion", "1")
	gitIn(t, ws, "config", "extensions.ccyPreflightTestUnknown", "true")

	got := preflightRun(t, ws)

	if got.code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", got.code, got.stderr)
	}

	if got.stdout != "" {
		t.Fatalf("stdout %q: the entrypoint must not carry on, nor claim git read the folder", got.stdout)
	}

	for name, pattern := range map[string]string{
		"the container's git version is named": `(?m)^ERROR: the container's git \(git version .*\) cannot read ` + regexp.QuoteMeta(ws) + `$`,
		"git's own message is carried":         `(?m)^fatal: unknown repository extension`,
		"the extension is named":               `(?i)ccypreflighttestunknown`,
		"the session is said not to start":     `(?m)^Claude is not started: a session without git has no hooks and cannot commit\.$`,
		"the cause is hinted":                  `(?m)^If the host's git is newer, the repository may use a feature this git predates\.$`,
	} {
		if !regexp.MustCompile(pattern).MatchString(got.stderr) {
			t.Errorf("%s: no match for %s in %q", name, pattern, got.stderr)
		}
	}
}

func TestTheGitPreflightAnswersForTheWorkspaceNotForInheritedRepositoryVariables(t *testing.T) {
	t.Parallel()

	ws := filepath.Join(t.TempDir(), "ws")
	other := filepath.Join(t.TempDir(), "other")
	for _, dir := range []string{ws, other} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, other, "init", "-q")

	got := preflightRun(t, ws, "export GIT_DIR="+filepath.Join(other, ".git")+"\n")

	if got.code != 1 || !regexp.MustCompile(`(?i)not a git repository`).MatchString(got.stderr) {
		t.Fatalf("exit %d, stdout %q, stderr %q: the folder is no repository, whatever GIT_DIR names", got.code, got.stdout, got.stderr)
	}
}

func TestTheGitPreflightStopsTheSessionOnAFolderThatIsNotARepository(t *testing.T) {
	t.Parallel()

	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.Mkdir(ws, 0o750); err != nil {
		t.Fatal(err)
	}

	got := preflightRun(t, ws)

	if got.code != 1 || got.stdout != "" || !regexp.MustCompile(`(?i)not a git repository`).MatchString(got.stderr) {
		t.Fatalf("exit %d, stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}
}
