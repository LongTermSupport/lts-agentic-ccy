package sessions

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokenfailover"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdFailover names the subcommand that installs the token failover's timer (ccy#176).
const cmdFailover = "failover"

// verbEnable is the verb every ccy user unit takes to be installed.
const verbEnable = "enable"

// failoverMarker is the empty file the host's play writes to opt the host in to ccy's own
// failover timer (issue 197): $XDG_STATE_HOME/ccy/failover-autostart, else under ~/.local/state.
// A host that runs another scheduler, or none, never has it, so restore leaves its timer alone.
func (a *App) failoverMarker() string {
	state := a.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = a.Getenv("HOME") + "/.local/state"
	}

	return state + "/ccy/failover-autostart"
}

// ensureFailover makes sure the failover timer runs on a host that declared a token list and
// whose play opted it in with the marker, so a seat at its limit moves on without anyone starting
// the failover by hand. A host with no list is left alone, and so is one with no marker, which is
// said in one line. It is a convenience beside the restore, never a condition of it: a failure is
// a warning, and the line it prints is for a timer it had to install.
func (a *App) ensureFailover(ctx context.Context, registryDir string) {
	_, err := rootfs.Stat(tokenfailover.ListsPath(registryDir))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if err != nil {
		a.sayf("token failover timer not enabled: the token lists cannot be looked at: %v\n", err)

		return
	}

	marker := a.failoverMarker()

	if _, err = rootfs.Stat(marker); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			a.sayf("token failover timer not enabled: the host has not opted in (no %s)\n", marker)
		} else {
			a.sayf("token failover timer not enabled: the opt-in marker cannot be looked at: %v\n", err)
		}

		return
	}

	in := tokenfailover.Installer{Home: a.Getenv("HOME"), Runner: a.Runner, Lists: tokenfailover.ListsPath(registryDir)}

	changed, err := in.Enable(ctx)
	if err != nil {
		a.sayf("token failover timer not enabled: %v\n", err)

		return
	}

	if changed {
		a.sayf("token failover timer enabled.\n")
	}
}

// failover installs, removes or reports the user timer that runs the token failover. ccy owns
// the units' text (tokenfailover.Units), so a host never carries its own copy. enable is
// idempotent: a second run writes and reloads nothing. One line on stdout.
func (a *App) failover(ctx context.Context, args []string) term.ExitCode {
	// Installing resolves the lists file the engine will read, in the same way, so the unit names
	// it; removing and reporting need no path.
	lists := ""

	if len(args) == 1 && args[0] == verbEnable {
		sessions, err := registry.Dir(a.Getenv)
		if err != nil {
			return a.failed(err)
		}

		lists = tokenfailover.ListsPath(sessions)
	}

	return a.unitVerb(ctx, args, cmdFailover, func(home string) unitInstaller {
		return tokenfailover.Installer{Home: home, Runner: a.Runner, Lists: lists}
	})
}

// unitInstaller is what enable, disable and status of a ccy user unit ask of its installer.
type unitInstaller interface {
	Enable(ctx context.Context) (bool, error)
	Disable(ctx context.Context) (bool, error)
	Status(ctx context.Context) (userunit.Status, error)
}

// unitVerb is the enable, disable and status of one ccy user unit, its one line of stdout led by
// label.
func (a *App) unitVerb(ctx context.Context, args []string, label string, installer func(home string) unitInstaller) term.ExitCode {
	if len(args) != 1 || (args[0] != verbEnable && args[0] != "disable" && args[0] != "status") {
		return a.usageError(label + " takes one of enable, disable or status.")
	}

	home := a.Getenv("HOME")
	if home == "" {
		a.fail("HOME is not set, so there is no user unit directory to put the " + label + " unit in.")

		return term.ExitFailure
	}

	in := installer(home)

	switch args[0] {
	case verbEnable:
		changed, err := in.Enable(ctx)
		if err != nil {
			return a.failed(err)
		}

		if changed {
			a.out(label + " ENABLED (units written)\n")
		} else {
			a.out(label + " ENABLED (already installed)\n")
		}
	case "disable":
		removed, err := in.Disable(ctx)
		if err != nil {
			return a.failed(err)
		}

		if removed {
			a.out(label + " DISABLED\n")
		} else {
			a.out(label + " nothing to remove\n")
		}
	default:
		st, err := in.Status(ctx)
		if err != nil {
			return a.failed(err)
		}

		installed := "no"
		if st.Installed {
			installed = "yes"
		}

		a.out(label + " installed=" + installed + " enabled=" + st.Enabled + " active=" + st.Active + "\n")
	}

	return term.ExitOK
}
