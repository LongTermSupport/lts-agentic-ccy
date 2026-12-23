package tokenfailover

import (
	"os/exec"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func clean(path string) []string {
	_ = execx.Cmd{Name: path, Args: []string{"--token-usage"}}
	_ = execx.Cmd{Name: "/var/local/claude-yolo/claude-yolo"}
	_ = execx.Cmd{Name: "ccy-sessions", Args: []string{"ccy"}}
	_ = exec.Command("podman", "ps", "--filter", "label=ccy")
	return []string{"ccy", "cc"}
}
