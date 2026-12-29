package ccylaunch

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	defaultHostDirs = "/opt/claude-yolo|/dev/dri|/usr/share/zoneinfo\n"
	hostPathsProbe  = "source \"$1/common-pure.bash\"\nsource \"$1/host-paths.bash\"\n" +
		"printf '%s|%s|%s\\n' \"$DOCKERFILE_DIR\" \"$GPU_DEVICE_DIR\" \"$ZONEINFO_DIR\"\n"
)

// hostPaths is the three directories lib/host-paths.bash chooses when it is sourced the way the
// launcher sources it, run in cwd with override as the one CCY_*_DIR variable set; and how it ended.
func hostPaths(t *testing.T, cwd, override, value string) bashResult {
	t.Helper()

	env := os.Environ()
	for _, name := range []string{"CCY_DOCKERFILE_DIR", "CCY_GPU_DEVICE_DIR", "CCY_ZONEINFO_DIR"} {
		env = append(env, name+"=")
	}

	if override != "" {
		env = append(env, override+"="+value)
	}

	cmd := exec.CommandContext(t.Context(), "bash", "-s", "--", filepath.Join(launcherDir(t), "lib"))
	cmd.Stdin = strings.NewReader(hostPathsProbe)
	cmd.Env = env
	cmd.Dir = cwd

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

type hostDirOverride struct{ name, value string }

// The overrides fail at start: a directory that is missing, a whole tree, a system tree or
// relative is refused, and what is stored is the resolved path, so what was checked is what is used.
func TestTheHostDirOverridesFailFast(t *testing.T) {
	t.Parallel()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cwd := filepath.Join(dir, "cwd")
	if err := os.MkdirAll(filepath.Join(cwd, "dri"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(cwd, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("/dev", filepath.Join(dir, "devlink")); err != nil {
		t.Fatal(err)
	}

	accepted := map[string]struct {
		hostDirOverride
		want string
	}{
		"unset":                                {hostDirOverride{}, defaultHostDirs},
		"an empty override is the default":     {hostDirOverride{"CCY_GPU_DEVICE_DIR", ""}, defaultHostDirs},
		"an existing build context":            {hostDirOverride{"CCY_DOCKERFILE_DIR", dir}, dir + "|/dev/dri|/usr/share/zoneinfo\n"},
		"an absent GPU dir under a parent":     {hostDirOverride{"CCY_GPU_DEVICE_DIR", filepath.Join(dir, "absent")}, "/opt/claude-yolo|" + filepath.Join(dir, "absent") + "|/usr/share/zoneinfo\n"},
		"the default GPU dir named":            {hostDirOverride{"CCY_GPU_DEVICE_DIR", "/dev/dri"}, defaultHostDirs},
		"the default GPU dir with a slash":     {hostDirOverride{"CCY_GPU_DEVICE_DIR", "/dev/dri/"}, defaultHostDirs},
		"a symlinked build context, resolved":  {hostDirOverride{"CCY_DOCKERFILE_DIR", filepath.Join(dir, "link")}, cwd + "|/dev/dri|/usr/share/zoneinfo\n"},
		"a GPU dir with .. is stored resolved": {hostDirOverride{"CCY_GPU_DEVICE_DIR", filepath.Join(dir, "link", "..", "cwd", "dri")}, "/opt/claude-yolo|" + filepath.Join(cwd, "dri") + "|/usr/share/zoneinfo\n"},
	}

	for name, tc := range accepted {
		if res := hostPaths(t, "/", tc.name, tc.value); res.code != 0 || res.stdout != tc.want {
			t.Errorf("%s: got %q (exit %d, %q), want %q", name, res.stdout, res.code, res.stderr, tc.want)
		}
	}

	refused := []hostDirOverride{
		{"CCY_DOCKERFILE_DIR", filepath.Join(dir, "absent")},
		{"CCY_ZONEINFO_DIR", filepath.Join(dir, "absent")},
		{"CCY_GPU_DEVICE_DIR", filepath.Join(dir, "absent", "dri")},
		{"CCY_DOCKERFILE_DIR", "/"},
		{"CCY_GPU_DEVICE_DIR", filepath.Join(dir, "devlink", "shm")},
	}

	for _, whole := range []string{"/", "/dev", "/dev/", "/dev/dri/..", "//"} {
		refused = append(refused, hostDirOverride{"CCY_GPU_DEVICE_DIR", whole})
	}

	// Only the default or a directory outside the system trees: they would hand the container
	// what is no GPU.
	for _, system := range []string{"/proc", "/sys", "/dev/shm", "/dev/dri/renderD128", "/dev/dri/../shm"} {
		refused = append(refused, hostDirOverride{"CCY_GPU_DEVICE_DIR", system})
	}

	refused = append(refused, hostDirOverride{"CCY_DOCKERFILE_DIR", "/proc"}, hostDirOverride{"CCY_ZONEINFO_DIR", "/sys"})

	for _, tc := range refused {
		if res := hostPaths(t, "/", tc.name, tc.value); res.code == 0 {
			t.Errorf("%s=%s was accepted as %q", tc.name, tc.value, res.stdout)
		}
	}

	for _, name := range []string{"CCY_DOCKERFILE_DIR", "CCY_GPU_DEVICE_DIR", "CCY_ZONEINFO_DIR"} {
		for _, rel := range []string{"dri", ".", "./dri", "../cwd/dri"} {
			res := hostPaths(t, cwd, name, rel)

			if res.code == 0 || !strings.Contains(res.stderr, name+"="+rel+" is a relative path") {
				t.Errorf("%s=%s (relative): exit %d, stderr %q; want a refusal naming the variable", name, rel, res.code, res.stderr)
			}
		}
	}
}
