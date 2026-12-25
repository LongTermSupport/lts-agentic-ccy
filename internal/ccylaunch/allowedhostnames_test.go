package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const (
	allowedBuildTimeout = 10 * time.Minute
	allowedRunTimeout   = time.Minute
	nobody              = "65534"
)

// allowedLaunch is the launcher's own call, check_allowed_hostname || exit 1, in the project
// folder the process runs in.
const allowedLaunch = `source "$1" || exit 90
SCRIPT_DIR="$2"
check_allowed_hostname || exit 1
`

// allowedWorld is the real library and the real Go front it reads the rule file through, in a
// directory an unprivileged user can read: root reads a file whatever its mode, so the case of a
// file that cannot be read runs as nobody.
type allowedWorld struct {
	t     *testing.T
	root  string
	lib   string
	front string
	env   []string
}

func publicDir(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := syscall.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// publicTree makes everything under root readable and runnable by anyone, whatever the umask.
func publicTree(t *testing.T, root string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		return syscall.Chmod(path, 0o755)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func newAllowedWorld(t *testing.T) *allowedWorld {
	t.Helper()

	dir := t.TempDir()
	// The directories a test makes are private; an unprivileged process has to pass through them.
	publicDir(t, dir)
	publicDir(t, filepath.Dir(dir))

	lib := filepath.Join(dir, "lib")
	publicDir(t, lib)

	if err := os.CopyFS(lib, os.DirFS(filepath.Join(launcherDir(t), "lib"))); err != nil {
		t.Fatal(err)
	}

	publicTree(t, lib)

	front := filepath.Join(dir, "front")
	publicDir(t, front)

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-o", filepath.Join(front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	publicTree(t, front)

	// common.bash looks for its container engine when sourced; a stub satisfies it.
	bin := filepath.Join(dir, "bin")
	publicDir(t, bin)

	if err := rootfs.WriteFile(filepath.Join(bin, "podman"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	return &allowedWorld{t: t, root: dir, lib: lib, front: front, env: append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CCY_CONTAINER_ENGINE=podman")}
}

// project is a project folder, with an allowed-hostnames file holding content as it is, so a last
// line with no newline stays without one, when content is not nil.
func (w *allowedWorld) project(name string, content *string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, name)
	publicDir(w.t, filepath.Join(dir, ".claude", "ccy"))

	for _, d := range []string{filepath.Join(dir, ".claude"), filepath.Join(dir, ".claude", "ccy")} {
		if err := syscall.Chmod(d, 0o755); err != nil {
			w.t.Fatal(err)
		}
	}

	if content != nil {
		if err := rootfs.WriteFile(filepath.Join(dir, ".claude", "ccy", "allowed-hostnames"), []byte(*content), 0o644); err != nil {
			w.t.Fatal(err)
		}
	}

	return dir
}

// verdict is how check_allowed_hostname ended in dir, and what it said, run as the unprivileged
// user when asUnprivileged is set.
func (w *allowedWorld) verdict(dir string, asUnprivileged bool) (code int, said string) {
	w.t.Helper()

	return w.launch(allowedLaunch, dir, asUnprivileged)
}

// launch runs script, which sources the library as $1 and is given the front's folder as $2, in
// dir, with stdout and stderr together.
func (w *allowedWorld) launch(script, dir string, asUnprivileged bool) (code int, said string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), allowedRunTimeout)
	defer cancel()

	args := []string{"bash", "-s", "--", filepath.Join(w.lib, "common.bash"), w.front}
	if asUnprivileged {
		args = append([]string{"setpriv", "--reuid=" + nobody, "--regid=" + nobody, "--clear-groups"}, args...)
	}

	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(script)
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(w.env), "PWD="+dir)

	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("%v did not run: %v", args[:1], err)
		}

		code = exit.ExitCode()
	}

	return code, out.String()
}

func thisHost(t *testing.T) string {
	t.Helper()

	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	return host
}

func text(s string) *string { return &s }

// The rule is a restriction, so every way of failing to read it must stop the launch rather than
// lift the restriction (fedora-desktop#293). The launcher calls it as check_allowed_hostname ||
// exit 1, which turns errexit off inside it: a rule file that could not be opened used to run its
// read loop zero times and read as no restriction, and a last line with no newline (a never typed
// without one) was dropped the same way.
// Ports scripts/test-ccy-allowed-hostnames.bash of fedora-desktop.
func TestTheHostRuleIsTheFilesPatternsAndNoFileIsNoRule(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	host := thisHost(t)

	for name, tc := range map[string]struct {
		content *string
		want    int
	}{
		"this host listed: allowed":  {text(host + "\n"), 0},
		"another host only: refused": {text("some-other-host\n"), 1},
		"no file: no restriction":    {nil, 0},
	} {
		if code, said := w.verdict(w.project(strings.ReplaceAll(name, " ", "-"), tc.content), false); code != tc.want {
			t.Errorf("%s: exit %d, want %d: %s", name, code, tc.want, said)
		}
	}
}

func TestALastLineWithNoNewlineIsRead(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)

	code, said := w.verdict(w.project("never-nonl", text("never")), false)
	if code != 1 || !strings.Contains(said, "disabled for this project") {
		t.Errorf("never with no newline: exit %d, %q; want a refusal naming never", code, said)
	}

	if code, said := w.verdict(w.project("mine-nonl", text(thisHost(t))), false); code != 0 {
		t.Errorf("this host with no newline: exit %d, %q; want allowed", code, said)
	}
}

func TestAFileThatIsThereAndCannotBeReadStopsTheLaunch(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.project("locked", text(thisHost(t)+"\n"))

	if err := os.Chmod(filepath.Join(dir, ".claude", "ccy", "allowed-hostnames"), 0); err != nil {
		t.Fatal(err)
	}

	code, said := w.verdict(dir, os.Geteuid() == 0)
	if code != 1 || !strings.Contains(said, "allowed-hostnames cannot be read") {
		t.Errorf("unreadable: exit %d, %q; want a refusal naming the file", code, said)
	}
}

// A container can put a link at the file, and a link is refused, never followed.
func TestALinkAtTheFileIsRefusedNeverFollowed(t *testing.T) {
	t.Parallel()

	w := newAllowedWorld(t)
	dir := w.project("linked", nil)

	target := filepath.Join(w.root, "host-allows-this-host")
	if err := rootfs.WriteFile(target, []byte(thisHost(t)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(target, filepath.Join(dir, ".claude", "ccy", "allowed-hostnames")); err != nil {
		t.Fatal(err)
	}

	code, said := w.verdict(dir, false)
	if code != 1 || !strings.Contains(said, "is a link") {
		t.Errorf("a link: exit %d, %q; want a refusal naming a link", code, said)
	}
}
