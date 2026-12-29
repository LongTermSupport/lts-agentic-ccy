package ccylaunch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// scriptRun runs script as a bash file and gives what it said, complained and exited with.
func scriptRun(t *testing.T, script string, env []string, args ...string) (said, complained string, code int) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "probe.bash")
	if err := rootfs.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(context.Background(), "bash", append([]string{path}, args...)...)
	cmd.Env = append(cmd.Environ(), env...)

	var out, errOut strings.Builder

	cmd.Stdout, cmd.Stderr = &out, &errOut

	err := cmd.Run()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// The base image's ID is the one probe the launcher's body makes itself. A stand-in for a failed
// one would compare as a changed base and rebuild the project image (issue 250).
func TestAFailedBaseImageProbeEndsTheLaunchRatherThanRebuilding(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	// The probe's exit ends the launch only under the launcher's errexit.
	const errexit = "set -e\n"
	if !strings.Contains(launcher, "\n"+errexit) {
		t.Fatalf("the launcher no longer says %q", errexit)
	}

	var probe string

	for line := range strings.Lines(launcher) {
		if strings.HasPrefix(strings.TrimSpace(line), "current_base_image=$(") {
			probe += line
		}
	}

	if strings.Count(probe, "\n") != 1 {
		t.Fatalf("want the launcher's one base image probe, got %q", probe)
	}

	said, complained, code := scriptRun(t, errexit+"container_cmd() { return 1; }\n"+probe+"echo went on\n", nil)
	if code != 1 || said != "" {
		t.Errorf("a failed probe: exit %d saying %q, want exit 1 saying nothing; stderr %q", code, said, complained)
	}
}

// The launcher asks "is this image there" through ccy_image_exists. A probe that fails is not
// "no image": it ends the launch, even when the question is the condition of an if (issue 250).
func TestAFailedImageProbeEndsTheLaunchRatherThanReadingAsNoImage(t *testing.T) {
	t.Parallel()

	front := t.TempDir()
	stub := "#!/usr/bin/env bash\n[ \"$FRONT_ANSWER\" = fails ] && exit 1\necho \"$FRONT_ANSWER\"\n"

	if err := rootfs.WriteFile(filepath.Join(front, "claude-yolo"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}

	// The library looks for its engine as it loads.
	if err := rootfs.WriteFile(filepath.Join(front, "podman"), []byte("#!/usr/bin/env bash\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	const script = `set -euo pipefail
source "$1"
SCRIPT_DIR="$2" CONTAINER_ENGINE=podman
if ccy_image_exists image-A; then echo there; else echo "not there"; fi
`

	lib := filepath.Join(launcherDir(t), "lib", "common.bash")

	for _, tc := range []struct {
		answer, said string
		code         int
	}{
		{"yes", "there\n", 0},
		{"no", "not there\n", 0},
		{"fails", "", 1},
	} {
		env := []string{"FRONT_ANSWER=" + tc.answer, "PATH=" + front + ":" + os.Getenv("PATH")}

		if said, complained, code := scriptRun(t, script, env, lib, front); code != tc.code || said != tc.said {
			t.Errorf("front answers %s: exit %d saying %q, want %d saying %q; stderr %q",
				tc.answer, code, said, tc.code, tc.said, complained)
		}
	}
}
