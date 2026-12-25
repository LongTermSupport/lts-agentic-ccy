package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gpuFlagsOf is gpu_device_flags of dir as the launcher consumes it: its text, and the number of
// argv elements a mapfile of it gives.
func gpuFlagsOf(t *testing.T, dir string) (text, argv string) {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")
	res := runBash(t, "source \"$1\" || exit 90\ngpu_device_flags \"$2\"\nmapfile -t f < <(gpu_device_flags \"$2\")\necho \"${#f[@]}\" >&2\n", lib, dir)

	if res.code != 0 {
		t.Fatalf("gpu_device_flags %q ended %d: %s", dir, res.code, res.stderr)
	}

	return res.stdout, strings.TrimSpace(res.stderr)
}

// podman aborts the run (exit 125, stat of the device: no such file) on a host with no DRM node,
// as every headless server is, so the device flags are a function of a path: present gives the pair
// of argv elements, absent gives nothing and is not an error, because a missing GPU is the answer.
// Ports scripts/test-ccy-gpu-device.bash of fedora-desktop.
func TestTheGPUFlagsAreAFunctionOfThePath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dri := filepath.Join(dir, "dri")

	if err := os.Mkdir(dri, 0o700); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct{ path, text, argv string }{
		"a present directory is --device path:path, one per line": {dri, "--device\n" + dri + ":" + dri + "\n", "2"},
		"an absent path is nothing, and no error":                 {filepath.Join(dir, "absent"), "", "0"},
		"a path that is not a directory is nothing":               {file, "", "0"},
	} {
		if text, argv := gpuFlagsOf(t, tc.path); text != tc.text || argv != tc.argv {
			t.Errorf("%s: text %q, argv %s; want %q, %s", name, text, argv, tc.text, tc.argv)
		}
	}
}

// The launcher carries no unconditional device line and puts the flags in its run argv; a helper
// that is defined and not consumed would leave the abort in place.
func TestTheLauncherConsumesTheGPUFlagsAndNothingElseNamesTheDevice(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join(launcherDir(t), "claude-yolo"))
	if err != nil {
		t.Fatal(err)
	}

	text := string(raw)

	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--device /dev/dri:/dev/dri") {
			t.Errorf("the launcher passes the device unconditionally: %q", line)
		}
	}

	for name, want := range map[string]string{
		"the run argv expands the flags":           `"${GPU_DEVICE_FLAGS[@]}"`,
		"the flags are captured with their status": `GPU_DEVICE_TEXT=$(gpu_device_flags "$GPU_DEVICE_DIR") || {`,
		"the flags are filled from the capture":    `! IFS=$'\n' read -r -d '' -a GPU_DEVICE_FLAGS <<<"$GPU_DEVICE_TEXT"`,
	} {
		if strings.Count(text, want) != 1 {
			t.Errorf("%s: want exactly one %q", name, want)
		}
	}

	if strings.Contains(text, "GPU_DEVICE_FLAGS < <(") {
		t.Error("the flags are read through a process substitution, whose wait fails falsely under load")
	}
}
