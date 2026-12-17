package ccc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccygit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
)

// The session can write the folder's .git, and the host runs git in that folder after it. These
// tests run a real git against a .git the session has tampered with (issue 213): each plants one
// thing that would run code or commit another folder. Each plant has a control that shows it
// works under a plain git, so a pass is the protection and not a plant that does nothing, and the
// protected run must succeed and commit the session's work, so git really ran.

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is not installed; these tests run a real git and cannot pass without it: %v", err)
	}
}

// sessionStart is the instant every snapshot in these tests is taken to have begun.
var sessionStart = time.Date(2026, time.December, 17, 1, 0, 0, 0, time.UTC)

// plainEnv gives an unconfined git an identity and no ambient configuration.
var plainEnv = []string{
	"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	"GIT_AUTHOR_NAME=Pat Example", "GIT_AUTHOR_EMAIL=pat@localhost",
	"GIT_COMMITTER_NAME=Pat Example", "GIT_COMMITTER_EMAIL=pat@localhost",
}

// plainGit runs an unconfined git, as the tests' own setup and controls do, and returns what it
// printed; env is added to the environment when it is not nil.
func plainGit(t *testing.T, env []string, args ...string) []byte {
	t.Helper()
	out, err := runPlainGit(t, env, args...)
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return out
}

// controlGit runs an unconfined git whose own failure does not matter: a control only asks
// whether the planted program started.
func controlGit(t *testing.T, args ...string) {
	t.Helper()
	if out, err := runPlainGit(t, plainEnv, args...); err != nil {
		t.Logf("control: git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func runPlainGit(t *testing.T, env []string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd.CombinedOutput()
}

// tampered is a folder ccc prepared, with a change the session made, and the marker directory
// the planted programs write into.
type tampered struct {
	folder, markers string
}

func newTampered(t *testing.T) tampered {
	t.Helper()
	requireGit(t)
	root := t.TempDir()
	folder := filepath.Join(root, "CCC")
	// The repository is made by a plain git, as ccc leaves it: gitx v0.4.1's own git init of a
	// folder that has no .git yet fails under git 2.47 (it pins GIT_DIR as <folder>/.git/., which git
	// cannot create), so prepareFolder is given a folder that already is one and does the rest.
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	plainGit(t, nil, "-C", folder, "init", "--quiet", "--initial-branch", firstBranch)
	for _, kv := range [][2]string{{"user.name", "Pat Example"}, {"user.email", "pat@localhost"}} {
		plainGit(t, nil, "-C", folder, "config", "--local", kv[0], kv[1])
	}
	write(t, filepath.Join(folder, "start.txt"), "the folder as ccc starts it\n", 0o600)
	plainGit(t, nil, "-C", folder, "add", "--all")
	plainGit(t, nil, "-C", folder, "commit", "--quiet", "--message", "start")
	markers := filepath.Join(root, "markers")
	if err := os.Mkdir(markers, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "session-work.txt"), "the session's change\n", 0o600)
	return tampered{folder: folder, markers: markers}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// program is a script that records its own name in the marker directory.
func (w tampered) program(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(w.markers, name+".sh")
	write(t, path, "#!/bin/sh\ntouch '"+filepath.Join(w.markers, name+".ran")+"'\nexit 0\n", 0o700)
	return path
}

// ran lists the planted programs that ran.
func (w tampered) ran(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(w.markers)
	if err != nil {
		t.Fatal(err)
	}
	var ran []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".ran") {
			ran = append(ran, e.Name())
		}
	}
	return ran
}

func (w tampered) appendConfig(t *testing.T, lines ...string) {
	t.Helper()
	path := filepath.Join(w.folder, ".git", "config")
	f, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

// committed lists the paths in the folder's HEAD, read by a git that starts no program.
func (w tampered) committed(t *testing.T) string {
	t.Helper()
	return string(plainGit(t, nil, "-C", w.folder, "ls-tree", "-r", "--name-only", "HEAD"))
}

func (w tampered) hooksIn(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"pre-commit", "post-commit", "commit-msg", "pre-auto-gc"} {
		write(t, filepath.Join(dir, hook), "#!/bin/sh\ntouch '"+filepath.Join(w.markers, hook+".ran")+"'\n", 0o700)
	}
}

// plants is one way a session could make the host's git start a program, with the git commands
// that start it when nothing confines git. core.pager and core.editor are not here: git starts
// them only on a terminal, so no control can show them running and a pass would prove nothing;
// gitx's own tests pin them, and ccc's verbs are never interactive.
var plants = []struct {
	name    string
	plant   func(t *testing.T, w tampered)
	control [][]string
}{
	{"hooks in .git/hooks", func(t *testing.T, w tampered) {
		w.hooksIn(t, filepath.Join(w.folder, ".git", "hooks"))
	}, [][]string{{"add", "--all"}, {"commit", "--quiet", "--message", "plain"}}},
	{"core.hooksPath", func(t *testing.T, w tampered) {
		own := filepath.Join(w.markers, "own-hooks")
		w.hooksIn(t, own)
		w.appendConfig(t, "[core]", "\thooksPath = "+own)
	}, [][]string{{"add", "--all"}, {"commit", "--quiet", "--message", "plain"}}},
	{"core.fsmonitor", func(t *testing.T, w tampered) {
		w.appendConfig(t, "[core]", "\tfsmonitor = "+w.program(t, "fsmonitor"))
	}, [][]string{{"status"}}},
}

func TestAPlantedProgramRunsUnderAPlainGit(t *testing.T) {
	for _, p := range plants {
		t.Run(p.name, func(t *testing.T) {
			w := newTampered(t)
			p.plant(t, w)
			for _, args := range p.control {
				controlGit(t, append([]string{"-C", w.folder}, args...)...)
			}
			if len(w.ran(t)) == 0 {
				t.Fatalf("nothing planted by %s ran under a plain git: the plant proves nothing", p.name)
			}
		})
	}
}

func TestAPlantedProgramDoesNotRunInTheSnapshotWhichStillCommitsTheWork(t *testing.T) {
	for _, p := range plants {
		t.Run(p.name, func(t *testing.T) {
			w := newTampered(t)
			p.plant(t, w)
			if err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart); err != nil {
				t.Fatalf("the snapshot did not run: %v", err)
			}
			if ran := w.ran(t); len(ran) != 0 {
				t.Fatalf("the session's code ran on the host: %v", ran)
			}
			if !strings.Contains(w.committed(t), "session-work.txt") {
				t.Fatal("git did not run: the session's change is not committed")
			}
		})
	}
}

// core.sshCommand is refused outright, which is stronger than neutralising it: no git verb starts.
func TestAPlantedSSHCommandIsRefusedBeforeAnyGitRuns(t *testing.T) {
	w := newTampered(t)
	w.appendConfig(t, "[core]", "\tsshCommand = "+w.program(t, "sshcommand"))
	err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart)
	if !errors.Is(err, gitx.ErrRepositoryProgram) {
		t.Fatalf("want the repository's program refused, got %v", err)
	}
	if ran := w.ran(t); len(ran) != 0 {
		t.Fatalf("the session's code ran on the host: %v", ran)
	}
}

// core.worktree names another folder: a git that believed it would commit that folder's files into
// this repository.
func plantWorktree(t *testing.T, w tampered) {
	t.Helper()
	other := filepath.Join(filepath.Dir(w.folder), "other-folder")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(other, "private.txt"), "not this repository's\n", 0o600)
	w.appendConfig(t, "[core]", "\tworktree = "+other)
}

func TestAPlantedWorktreeIsFollowedByAPlainGit(t *testing.T) {
	w := newTampered(t)
	plantWorktree(t, w)
	for _, args := range [][]string{{"add", "--all"}, {"commit", "--quiet", "--message", "plain"}} {
		controlGit(t, append([]string{"-C", w.folder}, args...)...)
	}
	if !strings.Contains(w.committed(t), "private.txt") {
		t.Fatal("a plain git did not commit the other folder: the plant proves nothing")
	}
}

func TestAPlantedWorktreeDoesNotCommitAnotherFolder(t *testing.T) {
	w := newTampered(t)
	plantWorktree(t, w)
	if err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart); err != nil {
		t.Fatalf("the snapshot did not run: %v", err)
	}
	committed := w.committed(t)
	if strings.Contains(committed, "private.txt") {
		t.Fatalf("another folder's file was committed: %s", committed)
	}
	if !strings.Contains(committed, "session-work.txt") {
		t.Fatalf("git did not run on the folder: %s", committed)
	}
}

// A .git that is a file naming another repository: git would work in that repository.
func plantGitfile(t *testing.T, w tampered) (heads string) {
	t.Helper()
	elsewhere := filepath.Join(filepath.Dir(w.folder), "elsewhere")
	plainGit(t, nil, "init", "--quiet", elsewhere)
	if err := os.RemoveAll(filepath.Join(w.folder, ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(w.folder, ".git"), "gitdir: "+filepath.Join(elsewhere, ".git")+"\n", 0o600)
	return filepath.Join(elsewhere, ".git", "refs", "heads")
}

func commitsIn(t *testing.T, heads string) int {
	t.Helper()
	entries, err := os.ReadDir(heads)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestAGitfileIsFollowedByAPlainGit(t *testing.T) {
	w := newTampered(t)
	heads := plantGitfile(t, w)
	for _, args := range [][]string{{"add", "--all"}, {"commit", "--quiet", "--message", "plain"}} {
		controlGit(t, append([]string{"-C", w.folder}, args...)...)
	}
	if commitsIn(t, heads) == 0 {
		t.Fatal("a plain git did not commit into the other repository: the plant proves nothing")
	}
}

func TestAGitfileNamingAnotherRepositoryIsRefusedAndNothingIsCommittedThere(t *testing.T) {
	w := newTampered(t)
	heads := plantGitfile(t, w)
	err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart)
	if !errors.Is(err, gitx.ErrRepositoryRedirect) {
		t.Fatalf("want the redirect refused, got %v", err)
	}
	if n := commitsIn(t, heads); n != 0 {
		t.Fatalf("the other repository got %d commit(s)", n)
	}
}

// The session starts with <folder>/.git as a bind source, and podman follows a symbolic link there
// and relabels what it names: a .git that is not a real folder is refused before it is mounted.
func TestAFolderWhoseGitIsNotARealFolderIsRefusedBeforeTheSession(t *testing.T) {
	requireGit(t)
	for name, plant := range map[string]func(t *testing.T, folder, target string){
		"a symbolic link": func(t *testing.T, folder, target string) {
			if err := os.Symlink(target, filepath.Join(folder, ".git")); err != nil {
				t.Fatal(err)
			}
		},
		"a gitfile": func(t *testing.T, folder, target string) {
			write(t, filepath.Join(folder, ".git"), "gitdir: "+target+"\n", 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			folder := filepath.Join(root, "CCC")
			target := filepath.Join(root, "elsewhere")
			for _, dir := range []string{folder, target} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			plant(t, folder, target)
			err := prepareFolder(t.Context(), ccygit.New(execx.OS{}), folder, Claude, Identity{Login: "pat"})
			if err == nil || !strings.Contains(err.Error(), ".git") {
				t.Fatalf("want a refusal naming .git, got %v", err)
			}
		})
	}
}
