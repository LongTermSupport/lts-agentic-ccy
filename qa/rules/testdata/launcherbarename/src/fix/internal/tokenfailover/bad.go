package tokenfailover

import (
	"context"
	"os/exec"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const launcher = "ccy"

// usage is the defect: the failover's timer has no shell alias, so "ccy" is no program to it.
func usage() execx.Cmd {
	return execx.Cmd{Name: "ccy", Args: []string{"--token-usage", "--json"}} // want `"ccy" is a shell alias.*registry.LauncherOf`
}

func others(ctx context.Context) error {
	_ = execx.Cmd{launcher, nil}                 // want `"ccy" is a shell alias`
	_ = exec.Command("cc")                       // want `"cc" is a shell alias`
	_ = exec.CommandContext(ctx, "ccy", "--top") // want `"ccy" is a shell alias`
	_, err := exec.LookPath("cc")                // want `"cc" is a shell alias`
	return err
}

// A wrapper looks its program up on PATH too.
func wrapped(extra []string) {
	_ = execx.Cmd{Name: "sudo", Args: []string{"-u", "a", "ccy", "--top"}}        // want `"ccy" is a shell alias`
	_ = execx.Cmd{Name: "timeout", Args: append([]string{"30", "ccy"}, extra...)} // want `"ccy" is a shell alias`
	_ = exec.Command("env", "A=b", "cc")                                          // want `"cc" is a shell alias`
}
