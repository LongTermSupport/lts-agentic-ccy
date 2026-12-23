package sessions

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatusage"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdUsageSnapshot names the subcommand that installs the timer writing each seat's usage file.
const cmdUsageSnapshot = "usage-snapshot"

// usageSnapshot installs, removes or reports that timer (seatusage.Units).
func (a *App) usageSnapshot(ctx context.Context, args []string) term.ExitCode {
	return a.unitVerb(ctx, args, cmdUsageSnapshot, func(home string) unitInstaller {
		return seatusage.Units(home, a.Runner)
	})
}
