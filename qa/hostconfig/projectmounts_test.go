package hostconfig

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// load_project_mounts (lib/common.bash) with a stand-in ccy-teams that answers as $2 says.
const projectMountsScript = `set -euo pipefail
# Sourcing asks for a container engine on PATH; none is run here.
CCY_CONTAINER_ENGINE=true
source "$1/lib/common.bash" || exit 94
ccy_launch_unattended() { return 1; }
ccy-teams() {
    [ "$*" = "internal project-mounts" ] || exit 95
    [ "$answer" = approved ] || return 1
    printf '%s\n' -v /srv/data:/data:ro
}
answer="$2"
DOCKER_MOUNTS=(-v /host:/workspace:Z)
status=0
load_project_mounts || status=$?
printf '%s\n' "status=$status" "${DOCKER_MOUNTS[@]}"
`

func TestProjectMountsReachTheEngineOnlyAsCcyTeamsAnswers(t *testing.T) {
	t.Parallel()

	launcherDir := filepath.Join(reporoot.Dir(t), "files", "var", "local", "claude-yolo")

	for answer, want := range map[string]string{
		"approved": "status=0\n-v\n/host:/workspace:Z\n-v\n/srv/data:/data:ro\n",
		"refused":  "status=1\n-v\n/host:/workspace:Z\n",
	} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()

			cmd := exec.CommandContext(t.Context(), "bash", "-s", "--", launcherDir, answer)
			cmd.Stdin = strings.NewReader(projectMountsScript)

			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("bash: %v", err)
			}

			if string(out) != want {
				t.Errorf("got %q, want %q", out, want)
			}
		})
	}
}
