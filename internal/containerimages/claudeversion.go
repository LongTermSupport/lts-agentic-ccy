package containerimages

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/claudeversion"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	verbClaudeVersion = "claude-version"
	latestURL         = "https://registry.npmjs.org/@anthropic-ai/claude-code/latest"
)

// claudeVersion prints the exact Claude Code version an image build installs here, and nothing
// else on stdout, because the build takes it as an argument.
func (a App) claudeVersion(ctx context.Context) term.ExitCode {
	version, err := a.exactClaudeVersion(ctx)
	if err != nil {
		if code := a.print(a.Env.Stderr, fmt.Sprintf("container-images: %v\n", err)); code != term.ExitOK {
			return code
		}
		return term.ExitFailure
	}
	return a.print(a.Env.Stdout, version+"\n")
}

func (a App) exactClaudeVersion(ctx context.Context) (string, error) {
	wanted, err := claudeversion.Wanted(filepath.Join(a.Env.Home, ".config", "claude-yolo", "claude-code-version"))
	if err != nil {
		return "", err
	}
	return claudeversion.Exact(wanted, func() ([]byte, error) {
		res, err := a.Env.Runner.Run(ctx, execx.Cmd{Name: "curl", Args: []string{"-fsSL", "--max-time", "30", latestURL}})
		if err != nil {
			return nil, fmt.Errorf("curl %s: %s: %w", latestURL, strings.TrimSpace(string(res.Stderr)), err)
		}
		return res.Stdout, nil
	})
}
