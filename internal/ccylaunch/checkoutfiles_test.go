package ccylaunch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const hostOnly = "HOST ONLY\n"

// hostFile is a host file outside the checkout that a container would like ccy to act on.
func hostFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host-only")
	if err := os.WriteFile(path, []byte(hostOnly), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// keptHost fails the test unless the host file still holds what hostFile wrote.
func keptHost(t *testing.T, path string) {
	t.Helper()
	if raw, err := rootfs.ReadFile(path); err != nil || string(raw) != hostOnly {
		t.Fatalf("the host file was changed: %q %v", raw, err)
	}
}

// filesRun is a bash question about a fresh checkout (its real path in place of each CHECKOUT).
func filesRun(t *testing.T, args ...string) *run {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	given := make([]string, len(args))
	for i, a := range args {
		given[i] = strings.ReplaceAll(a, "CHECKOUT", dir)
	}
	r := newRun(install(t), given...)
	r.front.Dir = dir
	return r
}

// link plants a link at rel in the run's checkout.
func (r *run) link(t *testing.T, rel, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(r.at(rel)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, r.at(rel)); err != nil {
		t.Fatal(err)
	}
}

// refused asserts exit 1 with the checkout file named on stderr and nothing on stdout.
func (r *run) refused(t *testing.T, rel string) {
	t.Helper()
	r.answered(t, term.ExitFailure)
	if r.stdout.Len() != 0 || !strings.Contains(r.stderr.String(), r.front.Dir+"/"+rel) {
		t.Fatalf("stdout %q stderr %q, want the refusal naming %s", r.stdout, r.stderr, rel)
	}
}

// F25: --private-mounts copies each private file the checkout holds (ccy.env.local, the pinned
// private-terms list) into the launch's private directory and prints the -v pair that binds each
// copy read-only at its workspace path, the relabel after: nothing for no file.
func TestPrivateMounts(t *testing.T) {
	t.Parallel()

	into := t.TempDir()
	r := filesRun(t, privateMountsFlag, "CHECKOUT", into, "")
	r.answered(t, term.ExitOK)
	if r.stdout.Len() != 0 {
		t.Fatalf("no file printed %q", r.stdout)
	}
	r = filesRun(t, privateMountsFlag, "CHECKOUT", into, "z")
	r.write(t, localRel, "export ROLE=a\n")
	r.write(t, pinnedTermsRel, "# Generated\nterm-a\n")
	r.answered(t, term.ExitOK)
	want := "-v\n" + filepath.Join(into, "ccy.env.local") + ":/workspace/.claude/ccy/ccy.env.local:ro,z\n" +
		"-v\n" + filepath.Join(into, "private-terms-pinned") + ":/workspace/.git/private-terms-pinned:ro,z\n"
	if r.stdout.String() != want {
		t.Fatalf("stdout %q, want %q", r.stdout, want)
	}
	for name, content := range map[string]string{"ccy.env.local": "export ROLE=a\n", "private-terms-pinned": "# Generated\nterm-a\n"} {
		if raw, err := rootfs.ReadFile(filepath.Join(into, name)); err != nil || string(raw) != content {
			t.Fatalf("the copy %s holds %q %v", name, raw, err)
		}
	}
}

// F25: the pinned list alone is bound, with no relabel when none is given.
func TestPrivateMountsBindsThePinnedListAlone(t *testing.T) {
	t.Parallel()

	into := t.TempDir()
	r := filesRun(t, privateMountsFlag, "CHECKOUT", into, "")
	r.write(t, pinnedTermsRel, "term-a\n")
	r.answered(t, term.ExitOK)
	want := "-v\n" + filepath.Join(into, "private-terms-pinned") + ":/workspace/.git/private-terms-pinned:ro\n"
	if r.stdout.String() != want {
		t.Fatalf("stdout %q, want %q", r.stdout, want)
	}
}

// F25: a checkout whose .git is a file (a linked worktree or a submodule) holds no pinned list at
// that path, so it binds nothing for it and the launch goes on, ccy.env.local still bound.
func TestPrivateMountsSkipsThePinnedListWhereGitIsAFile(t *testing.T) {
	t.Parallel()

	into := t.TempDir()
	r := filesRun(t, privateMountsFlag, "CHECKOUT", into, "")
	r.write(t, ".git", "gitdir: /elsewhere\n")
	r.write(t, localRel, "export ROLE=a\n")
	r.answered(t, term.ExitOK)
	want := "-v\n" + filepath.Join(into, "ccy.env.local") + ":/workspace/.claude/ccy/ccy.env.local:ro\n"
	if r.stdout.String() != want {
		t.Fatalf("stdout %q, want %q", r.stdout, want)
	}
}

// F25: the relabel is one of the two values the launcher passes, never a string that adds a mount
// option or a second mount.
func TestPrivateMountsRefusesARelabelThatIsNotAMountLabel(t *testing.T) {
	t.Parallel()

	for _, relabel := range []string{"z,rw", "z:/x", "Z,z", "x"} {
		filesRun(t, privateMountsFlag, "CHECKOUT", t.TempDir(), relabel).answered(t, term.ExitUsage)
	}
	for _, relabel := range []string{"z", "Z", ""} {
		filesRun(t, privateMountsFlag, "CHECKOUT", t.TempDir(), relabel).answered(t, term.ExitOK)
	}
}

// F25: a link at either file is refused, named, and not followed: nothing is printed, so the
// launch binds no host file a container chose (Plan 00266 review finding 1).
func TestPrivateMountsRefusesALink(t *testing.T) {
	t.Parallel()

	for _, rel := range []string{localRel, pinnedTermsRel} {
		into, host := t.TempDir(), hostFile(t)
		r := filesRun(t, privateMountsFlag, "CHECKOUT", into, "")
		r.link(t, rel, host)
		r.refused(t, rel)
		if entries, err := os.ReadDir(into); err != nil || len(entries) != 0 {
			t.Fatalf("a refused copy of %s left %v %v", rel, entries, err)
		}
	}
	for _, args := range [][]string{{privateMountsFlag}, {privateMountsFlag, "rel", t.TempDir(), ""}, {privateMountsFlag, "CHECKOUT", "rel", ""}, {privateMountsFlag, "CHECKOUT", t.TempDir(), "z", "extra"}} {
		filesRun(t, args...).answered(t, term.ExitUsage)
	}
}

// F25: --checkout-files writes the .gitignore and the dist as the prelude does, through the
// checkout's os.Root.
func TestCheckoutFilesWrites(t *testing.T) {
	t.Parallel()

	r := filesRun(t, checkoutFilesFlag, "CHECKOUT", "gitignore")
	r.answered(t, term.ExitOK)
	if r.stdout.String() != creatingGitignore || r.read(t, gitignoreRel) != gitignoreText {
		t.Fatalf("stdout %q, .gitignore %q", r.stdout, r.read(t, gitignoreRel))
	}
	r = filesRun(t, checkoutFilesFlag, "CHECKOUT", "dist")
	r.answered(t, term.ExitOK)
	if r.stderr.String() != writingDist || r.read(t, distRel) != distText {
		t.Fatalf("stderr %q, dist %q", r.stderr, r.read(t, distRel))
	}
	filesRun(t, checkoutFilesFlag, "CHECKOUT", "other").answered(t, term.ExitUsage)
}

// The bash library asks which of git's tracked files under .claude/ccy may not be tracked, so
// the list is stated once (issue 178): a path a line on stdin, the refused ones on stdout.
func TestCheckoutFilesNamesTheTrackedFilesAProjectMayNotTrack(t *testing.T) {
	t.Parallel()

	r := filesRun(t, checkoutFilesFlag, "CHECKOUT", "tracked")
	r.front.Stdin = strings.NewReader(".claude/ccy/.gitignore\n.claude/ccy/history.jsonl\n.claude/ccy/claude-supervise.py\n" +
		".claude/ccy/docs/README.md\n\"caf\\303\\251/README.md\"\n.claude/ccy/ccy.env.local\n\n")
	r.answered(t, term.ExitOK)
	want := ".claude/ccy/history.jsonl\n\"caf\\303\\251/README.md\"\n.claude/ccy/ccy.env.local\n"
	if r.stdout.String() != want {
		t.Fatalf("stdout %q, want %q", r.stdout, want)
	}
	r = filesRun(t, checkoutFilesFlag, "CHECKOUT", "tracked")
	r.front.Stdin = iotest.ErrReader(errors.New("pipe broke"))
	r.answered(t, term.ExitFailure)
}

// F25: a link at the .gitignore, the dist or ccy.env.local, or a .claude/ccy linked out of the
// checkout, is refused and named; the host file is untouched (Plan 00266 review finding 6).
func TestCheckoutFilesRefusesLinks(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ part, rel string }{
		{"gitignore", gitignoreRel}, {"dist", distRel}, {"dist", localRel},
	} {
		t.Run(c.rel, func(t *testing.T) {
			host := hostFile(t)
			r := filesRun(t, checkoutFilesFlag, "CHECKOUT", c.part)
			r.link(t, c.rel, host)
			r.refused(t, c.rel)
			keptHost(t, host)
		})
	}
	outside := t.TempDir()
	r := filesRun(t, checkoutFilesFlag, "CHECKOUT", "gitignore")
	r.link(t, ".claude/ccy", outside)
	r.answered(t, term.ExitFailure)
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("the write reached %s: %v %v", outside, entries, err)
	}
	dangling := filepath.Join(t.TempDir(), "made")
	r = filesRun(t, checkoutFilesFlag, "CHECKOUT", "gitignore")
	r.link(t, gitignoreRel, dangling)
	r.refused(t, gitignoreRel)
	if _, err := os.Lstat(dangling); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the write created the link's target: %v", err)
	}
}
