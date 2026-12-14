package sessions

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdScreenWatch names the subcommand that installs the screen-watch service (#188).
const cmdScreenWatch = "screen-watch"

// screenWatch installs, removes or reports the user service that runs the not-normal-screen
// detector. ccy owns the unit's text (screenwatch.Units), so a host never carries its own copy.
func (a *App) screenWatch(ctx context.Context, args []string) term.ExitCode {
	return a.unitVerb(ctx, args, cmdScreenWatch, func(home string) unitInstaller {
		return userunit.Installer{Home: home, Runner: a.Runner, Units: screenwatch.Units(), Main: screenwatch.ServiceName, Binary: screenwatch.Binary, RestartRunning: true}
	})
}
