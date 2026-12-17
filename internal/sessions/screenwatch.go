package sessions

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdScreenWatch names the subcommand that installs the screen-watch service (#188).
const cmdScreenWatch = "screen-watch"

// flagFeed is enable's one flag: it turns the failed-delivery feed on in the unit (Plan 00014 Task 3.3).
const flagFeed = "--feed"

// screenWatch installs, removes or reports the user service that runs the not-normal-screen
// detector. ccy owns the unit's text (screenwatch.Units), so a host never carries its own copy.
// `enable --feed` writes the unit with the feed on; a plain `enable` writes it without, so the flag
// left out removes what it switched on.
func (a *App) screenWatch(ctx context.Context, args []string) term.ExitCode {
	feed := len(args) == 2 && args[0] == verbEnable && args[1] == flagFeed
	if feed {
		args = args[:1]
	}

	return a.unitVerb(ctx, args, cmdScreenWatch, func(home string) unitInstaller {
		return userunit.Installer{
			Home: home, Runner: a.Runner, Units: screenwatch.Units(feed), Main: screenwatch.ServiceName,
			Binary: screenwatch.Binary, RestartRunning: true,
			Requires: func(ctx context.Context) error { return a.teamchatHasWhatItNeeds(ctx, feed) },
		}
	})
}

// teamchatHasWhatItNeeds refuses when this host's teamchat lacks a verb the detector goes through.
// The detector's only way to tell a coordinator is `teamchat notice`, so without it every notice
// would fail and queue. With the feed on it also reads `teamchat failures`, so without that the
// feed would fail every cycle: it is refused before anything is written.
func (a *App) teamchatHasWhatItNeeds(ctx context.Context, feed bool) error {
	if err := a.teamchatHas(ctx, "notice", "screen-watch posts through"); err != nil {
		return err
	}

	if feed {
		return a.teamchatHas(ctx, "failures", "screen-watch --feed reads")
	}

	return nil
}

// teamchatHas asks teamchat whether it knows a verb.
func (a *App) teamchatHas(ctx context.Context, verb, use string) error {
	if _, err := a.Runner.Run(ctx, execx.Cmd{Name: "teamchat", Args: []string{"help", verb}}); err != nil {
		return fmt.Errorf("%s `teamchat %s`, which this host's teamchat does not have (%w): enable it once teamchat has the verb", use, verb, err)
	}

	return nil
}
