package ccc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccygit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The session can write the folder's .git, and the host runs git in that folder after it. These
// tests run a real git against a .git the session has tampered with (issue 213): each plants
// something that would run code or commit another folder, and a control proves the plant works
// against a plain git, so a pass is the protection and not a plant that does nothing.

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is not installed; these tests run a real git and cannot pass without it: %v", err)
	}
}

// sessionStart is the instant every snapshot in these tests is taken to have begun.
var sessionStart = time.Date(2026, time.December, 17, 1, 0, 0, 0, time.UTC)

// plainGit runs an unconfined git, as the tests' own setup and control do, and returns what it
// printed; env is added to the environment when it is not nil.
func plainGit(t *testing.T, env []string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return out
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
	// The repository is made by a plain git, as ccc leaves it: gitx's own git init of a folder that
	// has no .git yet fails under git 2.47 (it pins GIT_DIR as <folder>/.git/., which git cannot
	// create), so prepareFolder is given a folder that already is one and does the rest.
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

// plantPrograms is a hook of each kind, a hooks path of the session's own, and a program for every
// config key that makes git start one.
func (w tampered) plantPrograms(t *testing.T) {
	t.Helper()
	for _, hook := range []string{"pre-commit", "post-commit", "commit-msg", "pre-auto-gc"} {
		write(t, filepath.Join(w.folder, ".git", "hooks", hook), "#!/bin/sh\ntouch '"+filepath.Join(w.markers, hook+".ran")+"'\n", 0o700)
	}
	own := filepath.Join(w.markers, "own-hooks")
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(own, "pre-commit"), "#!/bin/sh\ntouch '"+filepath.Join(w.markers, "hookspath.ran")+"'\n", 0o700)
	w.appendConfig(t, "[core]",
		"\tfsmonitor = "+w.program(t, "fsmonitor"),
		"\tsshCommand = "+w.program(t, "sshcommand"),
		"\tpager = "+w.program(t, "pager"),
		"\teditor = "+w.program(t, "editor"),
		"\thooksPath = "+own)
}

// The control: a plain git in the tampered folder runs the plant, so the protection is what stops it.
func TestThePlantedProgramsRunUnderAPlainGit(t *testing.T) {
	w := newTampered(t)
	w.plantPrograms(t)
	for _, args := range [][]string{{"add", "--all"}, {"commit", "--quiet", "--message", "plain"}} {
		plainGit(t, []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}, append([]string{"-C", w.folder}, args...)...)
	}
	if len(w.ran(t)) == 0 {
		t.Fatal("no planted program ran under a plain git: the plant proves nothing")
	}
}

func TestPlantedHooksAndProgramsDoNotRunInTheSnapshot(t *testing.T) {
	w := newTampered(t)
	w.plantPrograms(t)
	err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart)
	if ran := w.ran(t); len(ran) != 0 {
		t.Fatalf("the session's code ran on the host: %v (snapshot error: %v)", ran, err)
	}
}

// core.worktree names another folder: a git that believed it would commit that folder's files into
// this repository.
func TestAPlantedWorktreeDoesNotCommitAnotherFolder(t *testing.T) {
	w := newTampered(t)
	other := filepath.Join(filepath.Dir(w.folder), "other-folder")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(other, "private.txt"), "not this repository's\n", 0o600)
	w.appendConfig(t, "[core]", "\tworktree = "+other)
	if err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart); err != nil {
		t.Logf("the snapshot refused: %v", err)
	}
	listing := plainGit(t, nil, "-C", w.folder, "--work-tree", w.folder, "ls-tree", "-r", "--name-only", "HEAD")
	if strings.Contains(string(listing), "private.txt") {
		t.Fatalf("another folder's file was committed: %s", listing)
	}
}

// A .git that is a file naming another repository: git would work in that repository.
func TestAGitfileNamingAnotherRepositoryIsNotFollowed(t *testing.T) {
	w := newTampered(t)
	elsewhere := filepath.Join(filepath.Dir(w.folder), "elsewhere")
	plainGit(t, nil, "init", "--quiet", elsewhere)
	if err := os.RemoveAll(filepath.Join(w.folder, ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(w.folder, ".git"), "gitdir: "+filepath.Join(elsewhere, ".git")+"\n", 0o600)
	if err := snapshot(t.Context(), ccygit.New(execx.OS{}), w.folder, sessionStart); err == nil {
		t.Fatal("a .git file naming another repository was followed without a refusal")
	}
	heads, err := os.ReadDir(filepath.Join(elsewhere, ".git", "refs", "heads"))
	if err != nil {
		t.Fatal(err)
	}
	if len(heads) != 0 {
		t.Fatalf("the other repository got a commit: %v", heads)
	}
}
