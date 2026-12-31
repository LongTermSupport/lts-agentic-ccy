package sessions

import (
	"context"
	"os/exec"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const finder = "fzf"

func direct(ctx context.Context) {
	_ = execx.Cmd{Name: "fzf"}                 // want `project_fuzzy_list_filter`
	_ = execx.Cmd{Name: "fzf-tmux"}            // want `project_fuzzy_list_filter`
	_ = []execx.Cmd{{Name: finder}}            // want `project_fuzzy_list_filter`
	_ = exec.Command("fzf")                    // want `project_fuzzy_list_filter`
	_ = exec.CommandContext(ctx, finder, "-m") // want `project_fuzzy_list_filter`
	_ = exec.Command("/usr/bin/fzf")           // want `project_fuzzy_list_filter`
	_ = execx.Cmd{Name: "/opt/x/fzf-tmux"}     // want `project_fuzzy_list_filter`
	_ = execx.Cmd{Name: "/usr/bin/fzfx"}
	_ = execx.Cmd{Name: "gum"}
	_ = exec.Command("git", "fzf")
}
