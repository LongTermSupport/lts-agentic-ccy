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

// The base image's ID is the one probe the launcher's body makes itself. A stand-in for a failed
// one would compare as a changed base and rebuild the project image (issue 250).
func TestAFailedBaseImageProbeEndsTheLaunchRatherThanRebuilding(t *testing.T) {
	t.Parallel()

	var probe string

	for line := range strings.Lines(fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))) {
		if strings.HasPrefix(strings.TrimSpace(line), "current_base_image=$(") {
			probe += line
		}
	}

	if strings.Count(probe, "\n") != 1 {
		t.Fatalf("want the launcher's one base image probe, got %q", probe)
	}

	script := "set -euo pipefail\ncontainer_cmd() { return 1; }\n" + probe + "echo went on\n"

	said, err := exec.CommandContext(context.Background(), "bash", "-c", script).Output()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(said) != 0 {
		t.Errorf("a failed probe: err %v saying %q, want exit 1 saying nothing", err, said)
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
if ccy_image_exists image-A; then echo there; else echo "not there"; fi`

	lib := filepath.Join(launcherDir(t), "lib", "common.bash")

	for _, tc := range []struct {
		answer, said string
		code         int
	}{
		{"yes", "there\n", 0},
		{"no", "not there\n", 0},
		{"fails", "", 1},
	} {
		cmd := exec.CommandContext(context.Background(), "bash", "-c", script, "bash", lib, front)
		cmd.Env = append(cmd.Environ(), "FRONT_ANSWER="+tc.answer, "PATH="+front+":"+os.Getenv("PATH"))

		var said, complained strings.Builder

		cmd.Stdout, cmd.Stderr = &said, &complained

		err := cmd.Run()

		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatalf("front answers %s: %v", tc.answer, err)
		}

		if code := cmd.ProcessState.ExitCode(); code != tc.code || said.String() != tc.said {
			t.Errorf("front answers %s: exit %d saying %q, want %d saying %q; stderr %q",
				tc.answer, code, said.String(), tc.code, tc.said, complained.String())
		}
	}
}
