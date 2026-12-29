package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

const (
	distName = "ccy.env.local.dist"

	// syncScript is the launcher's own call, run in the project folder with SCRIPT_DIR the front.
	syncScript = `source "$1" || exit 90
ccy_env_local_dist_sync
`

	// mountScript is the argument list the launcher builds for ccy.env.local, one token per line, or
	// exit N when it cannot. The library resets CCY_MOUNT_RELABEL when sourced, so it is set after.
	mountScript = `source "$1" || exit 90
CCY_MOUNT_RELABEL="$2"
ccy_env_local_mount_args || { echo "exit $?"; exit 0; }
printf '%s\n' "${CCY_ENV_LOCAL_MOUNT[@]}"
`
)

// ranOut is how a bash process ended and what it said.
type ranOut struct {
	stdout, stderr string
	code           int
}

// run is script as one bash process in dir, as the launcher runs it, with SCRIPT_DIR the front
// and extra environment entries after it.
func (w *allowedWorld) run(script, dir string, extra []string, args ...string) ranOut {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{"-s", "--", filepath.Join(w.lib, "common.bash")}, args...)...)
	cmd.Stdin = strings.NewReader(script)
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(w.env), "PWD="+dir, "SCRIPT_DIR="+w.front)
	cmd.Env = append(cmd.Env, extra...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := ranOut{}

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

// sync is ccy_env_local_dist_sync in dir.
func (w *allowedWorld) sync(dir string) ranOut {
	w.t.Helper()

	return w.run(syncScript, dir, nil)
}

func (w *allowedWorld) dist(dir string) string { return filepath.Join(dir, ".claude", "ccy", distName) }

func (w *allowedWorld) local(dir string) string {
	return filepath.Join(dir, ".claude", "ccy", "ccy.env.local")
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func (w *allowedWorld) put(path, content string) {
	w.t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// currentDist is the dist ccy writes to a fresh project, and its version.
type currentDist struct {
	text    string
	version int
}

func (w *allowedWorld) written() currentDist {
	w.t.Helper()

	dir := w.project("probe", nil)

	if res := w.sync(dir); res.code != 0 {
		w.t.Fatalf("the sync of a fresh project ended %d: %s", res.code, res.stderr)
	}

	dist := currentDist{text: fileText(w.t, w.dist(dir))}
	fields := strings.Fields(firstLine(dist.text))

	version, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		w.t.Fatalf("the dist's first line %q does not end in a whole-number version", firstLine(dist.text))
	}

	dist.version = version

	return dist
}

// bashSyntax is how bash -n of file ended.
func (w *allowedWorld) bashSyntax(file string) int {
	w.t.Helper()

	err := exec.CommandContext(w.t.Context(), "bash", "-n", file).Run()
	if err == nil {
		return 0
	}

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		w.t.Fatal(err)
	}

	return exit.ExitCode()
}

// ccy owns .claude/ccy/, so ccy writes the tracked template ccy.env.local.dist on every launch:
// commented placeholders for one install's overrides, never secrets, never sourced.
// Ports scripts/test-ccy-env-local-dist.bash of fedora-desktop.
func TestAFreshProjectGetsTheDistWithItsVersionAndNothingSet(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	current := w.written()

	dir := w.project("fresh", nil)

	res := w.sync(dir)
	if res.code != 0 || res.stdout != "" || !strings.Contains(res.stderr, distName) {
		t.Errorf("fresh project: exit %d, stdout %q, stderr %q; want a pass that says it wrote the dist, nothing on stdout", res.code, res.stdout, res.stderr)
	}

	got := fileText(t, w.dist(dir))
	if got != current.text {
		t.Errorf("the dist written to a second project differs from the first:\n%s", got)
	}

	if want := "# " + distName + " version " + strconv.Itoa(current.version); firstLine(got) != want {
		t.Errorf("the dist's first line is %q, want %q", firstLine(got), want)
	}

	// A team is given by each launch, so the dist has nothing to say about the bus, and the
	// entrypoint refuses a bus variable it sets.
	for name, ok := range map[string]bool{
		"documents the hooks daemon role override": strings.Contains(got, "HOOKS_DAEMON_HOSTNAME"),
		"names no agent team bus variable":         !strings.Contains(got, "PINGBUS"),
		"says the role also names a new seat":      strings.Contains(got, "ccy --teams"),
		"is at least version 3":                    current.version >= 3,
	} {
		if !ok {
			t.Errorf("the dist %s", name)
		}
	}

	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			t.Errorf("the dist sets something: %q; every non-blank line is a comment", line)
		}
	}

	if code := w.bashSyntax(w.dist(dir)); code != 0 {
		t.Errorf("the dist is not valid bash: bash -n ended %d", code)
	}
}

func TestAnUpToDateDistIsLeftAsItWasAndAnOldOneIsRewritten(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	current := w.written()

	dir := w.project("upto", nil)
	w.sync(dir)

	if res := w.sync(dir); res.code != 0 || res.stdout != "" || res.stderr != "" || fileText(t, w.dist(dir)) != current.text {
		t.Errorf("an up-to-date dist: exit %d, stdout %q, stderr %q; want a pass, nothing said, the dist as it was", res.code, res.stdout, res.stderr)
	}

	w.put(w.dist(dir), "# "+distName+" version 0\n# old text\n")

	res := w.sync(dir)
	if res.code != 0 || fileText(t, w.dist(dir)) != current.text || !strings.Contains(res.stderr, "Updating .claude/ccy/"+distName) {
		t.Errorf("an old dist: exit %d, stderr %q; want a pass, the current dist written back, the update said", res.code, res.stderr)
	}
}

func TestADistFromANewerCcyIsNotRewrittenDown(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	version := w.written().version
	newer := version + 1

	dir := w.project("newer", nil)
	newerText := "# " + distName + " version " + strconv.Itoa(newer) + "\n# from a newer ccy\n"
	w.put(w.dist(dir), newerText)

	res := w.sync(dir)
	if res.code != 0 || fileText(t, w.dist(dir)) != newerText || !strings.Contains(res.stderr, "written by a newer ccy") {
		t.Errorf("a dist from a newer ccy: exit %d, stderr %q; want a pass, the dist kept, this ccy said to be older", res.code, res.stderr)
	}

	w.put(w.local(dir), "# based on "+distName+" version "+strconv.Itoa(version)+"\n")

	want := "based on " + distName + " version " + strconv.Itoa(version) + "; the dist is now version " + strconv.Itoa(newer)
	if res = w.sync(dir); !strings.Contains(res.stderr, want) {
		t.Errorf("a local file based on this ccy's version beside a newer dist: stderr %q; want %q", res.stderr, want)
	}
}

// A directory where the dist goes makes the write fail even for root, and a link a container put
// there is refused, never written through.
func TestADistThatCannotBeWrittenFailsTheSyncAndSaysWhy(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)

	dir := w.project("dirdist", nil)
	if err := os.Mkdir(w.dist(dir), 0o700); err != nil {
		t.Fatal(err)
	}

	if res := w.sync(dir); res.code != 1 || !strings.Contains(res.stderr, w.dist(dir)+" is a directory, not a regular file") {
		t.Errorf("a directory at the dist: exit %d, stderr %q; want a failure naming it", res.code, res.stderr)
	}

	linked := w.project("linkdist", nil)
	hostOnly := filepath.Join(w.root, "host-only")
	w.put(hostOnly, "HOST ONLY\n")

	if err := os.Symlink(hostOnly, w.dist(linked)); err != nil {
		t.Fatal(err)
	}

	if res := w.sync(linked); res.code != 1 || !strings.Contains(res.stderr, w.dist(linked)+" is a link") || fileText(t, hostOnly) != "HOST ONLY\n" {
		t.Errorf("a link at the dist: exit %d, stderr %q; want a failure naming the link and the host file untouched", res.code, res.stderr)
	}
}

// A real ccy.env.local, placed by the install's own IaC, names the dist version it was based on, and
// ccy warns when the dist has moved on. The file is never written by ccy.
func TestALocalFileOlderThanTheDistIsWarnedOf(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	current := strconv.Itoa(w.written().version)

	dir := w.project("local", nil)
	w.sync(dir)

	for name, tc := range map[string]struct{ content, warning string }{
		"no based-on line": {"export HOOKS_DAEMON_HOSTNAME=role-a\n", "has no '# based on " + distName + " version N' line"},
		"an older dist":    {"# based on " + distName + " version 0\nexport HOOKS_DAEMON_HOSTNAME=role-a\n", "based on " + distName + " version 0; the dist is now version " + current},
		"the current dist": {"# based on " + distName + " version " + current + "\nexport HOOKS_DAEMON_HOSTNAME=role-a\n", ""},
	} {
		w.put(w.local(dir), tc.content)

		res := w.sync(dir)
		if res.code != 0 || (tc.warning == "" && res.stderr != "") || !strings.Contains(res.stderr, tc.warning) {
			t.Errorf("a local file with %s: exit %d, stderr %q; want a pass saying %q", name, res.code, res.stderr, tc.warning)
		}

		if fileText(t, w.local(dir)) != tc.content {
			t.Errorf("a local file with %s was written by ccy", name)
		}
	}
}

// mountResult is the tokens ccy_env_local_mount_args builds in a project, one per line, or "exit N",
// the private config directory it copied into, and what it said.
type mountResult struct {
	tokens, cfg, said string
}

func (w *allowedWorld) mounts(dir, relabel string) mountResult {
	w.t.Helper()

	cfg := filepath.Join(w.t.TempDir(), "cfg")
	if err := os.Mkdir(cfg, 0o700); err != nil {
		w.t.Fatal(err)
	}

	res := w.run(mountScript, dir, []string{"CONFIG_TEMP=" + cfg}, relabel)

	return mountResult{tokens: strings.TrimSuffix(res.stdout, "\n"), cfg: cfg, said: res.stderr}
}

// What is bound read-only is a private copy of ccy.env.local, never the checkout path.
func TestTheLocalFileIsMountedAsAPrivateReadOnlyCopy(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.project("mounted", nil)

	content := "export HOOKS_DAEMON_HOSTNAME=role-a\n"
	w.put(w.local(dir), content)

	const target = "/workspace/.claude/ccy/ccy.env.local:ro"

	res := w.mounts(dir, "")
	if want := "-v\n" + filepath.Join(res.cfg, "ccy.env.local") + ":" + target; res.tokens != want {
		t.Errorf("the mount is %q, want a private copy bound read-only: %q", res.tokens, want)
	}

	if fileText(t, filepath.Join(res.cfg, "ccy.env.local")) != content {
		t.Error("the copy does not hold the checkout's file")
	}

	res = w.mounts(dir, "z")
	if want := "-v\n" + filepath.Join(res.cfg, "ccy.env.local") + ":" + target + ",z"; res.tokens != want {
		t.Errorf("the mount with a relabel is %q, want %q", res.tokens, want)
	}

	if err := os.Remove(w.local(dir)); err != nil {
		t.Fatal(err)
	}

	if res = w.mounts(dir, ""); res.tokens != "" {
		t.Errorf("no ccy.env.local: the mount is %q, want none", res.tokens)
	}
}

// A container can put a link at ccy.env.local to a host file: the launch stops naming the file,
// binds nothing and copies nothing.
func TestALocalFileThatIsNotAFileOrIsALinkStopsTheLaunch(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.project("refused", nil)

	if err := os.Mkdir(w.local(dir), 0o700); err != nil {
		t.Fatal(err)
	}

	if res := w.mounts(dir, ""); res.tokens != "exit 1" {
		t.Errorf("a ccy.env.local that is a directory: %q, want the launch stopped", res.tokens)
	}

	if err := os.Remove(w.local(dir)); err != nil {
		t.Fatal(err)
	}

	hostOnly := filepath.Join(w.root, "host-only")
	w.put(hostOnly, "HOST ONLY\n")

	if err := os.Symlink(hostOnly, w.local(dir)); err != nil {
		t.Fatal(err)
	}

	res := w.mounts(dir, "")
	if res.tokens != "exit 1" || !strings.Contains(res.said, w.local(dir)) {
		t.Errorf("a linked ccy.env.local: %q, stderr %q; want the launch stopped naming the file", res.tokens, res.said)
	}

	if left, err := os.ReadDir(res.cfg); err != nil || len(left) != 0 {
		t.Errorf("a linked ccy.env.local: %d entries copied (%v), want nothing", len(left), err)
	}
}
