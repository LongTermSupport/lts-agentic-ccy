package hostconfig

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// The gitignore checks of lib/common.bash in a repository whose config names an fsmonitor program
// that leaves a marker, then names another folder as its work tree and its common directory. A
// plain git call before that, so a git that never runs the program cannot pass this.
const hostGitScript = `set -euo pipefail
mapfile -t vars <<<"$(git rev-parse --local-env-vars)"
unset "${vars[@]}"
export HOME="$2" GIT_CONFIG_NOSYSTEM=1
cd "$2"
mkdir -p front repo/.claude/ccy
printf '#!/usr/bin/env bash\ntouch %q\nexit 1\n' "$2/marker" >monitor
printf '#!/usr/bin/env bash\n' >front/claude-yolo
chmod 700 monitor front/claude-yolo
cd repo
git init -q
printf '.claude/ccy/Dockerfile\n' >.gitignore
: >.claude/ccy/Dockerfile
git add .gitignore
git config core.fsmonitor "$2/monitor"

git ls-files >/dev/null 2>&1
[ -e "$2/marker" ] || exit 96
rm "$2/marker"
mkdir "$2/elsewhere"
git config core.worktree "$2/elsewhere"
# With this git reads core.worktree even though the common directory is given to it.
git config extensions.worktreeConfig true
printf '%s\n' "$2/elsewhere" >.git/commondir

# Sourcing asks for a container engine on PATH; none is run here.
CCY_CONTAINER_ENGINE=true
source "$1/lib/common.bash" || exit 94
SCRIPT_DIR="$2/front"
check_ccy_gitignore_safety >/dev/null 2>"$2/said"
grep -q 'Custom Dockerfile is gitignored' "$2/said" || exit 97
if [ -e "$2/marker" ]; then echo ran; else echo "not run"; fi
`

func TestTheLaunchersGitRunsNoProgramTheCheckoutNames(t *testing.T) {
	t.Parallel()

	launcherDir := filepath.Join(reporoot.Dir(t), "files", "var", "local", "claude-yolo")

	cmd := exec.CommandContext(t.Context(), "bash", "-s", "--", launcherDir, t.TempDir())
	cmd.Stdin = strings.NewReader(hostGitScript)

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v", err)
	}

	if string(out) != "not run\n" {
		t.Errorf("the checkout's fsmonitor program: got %q, want %q", out, "not run\n")
	}
}
