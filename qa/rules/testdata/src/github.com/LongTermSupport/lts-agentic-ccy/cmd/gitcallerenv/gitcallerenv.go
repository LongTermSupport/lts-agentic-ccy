package gitcallerenv

import (
	"os/exec"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/gitenv"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const program = "git"

func commands(dir string) []execx.Cmd {
	return []execx.Cmd{
		{Name: "git", Args: []string{"status"}, Dir: dir},                        // want `keeps the caller's repository variables`
		{Name: program, Dir: dir},                                                // want `keeps the caller's repository variables`
		{Name: "/usr/bin/git", Dir: dir, Unset: []string{"GIT_DIR"}},             // want `keeps the caller's repository variables`
		{Name: "git", Args: []string{"status"}, Dir: dir, Unset: gitenv.Vars()},
		{Name: "tmux", Args: []string{"ls"}},
	}
}

func direct() *exec.Cmd {
	return exec.Command("git", "status") // want `keeps the caller's repository variables`
}
