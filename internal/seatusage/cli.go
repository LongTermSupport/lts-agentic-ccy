package seatusage

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	// Command is the writer's installed name: only its unit calls it.
	Command = "_ccy-session-usage-snapshot"

	serviceName = "ccy-usage-snapshot.service"
	timerName   = "ccy-usage-snapshot.timer"
	unitDir     = ".config/systemd/user/"
	binary      = ".local/bin/" + Command

	exitOK     = 0
	exitFailed = 1
	exitUsage  = 64
)

const help = `_ccy-session-usage-snapshot - write each ccy seat's token usage to the file the seat reads

Usage:
    _ccy-session-usage-snapshot         write every running seat's ` + MountDest + "/" + SnapshotName + `
    _ccy-session-usage-snapshot -h | --help

Its user timer: ccy-sessions usage-snapshot enable | disable | status
`

const service = `[Unit]
Description=Write each ccy seat's token usage snapshot

[Service]
Type=oneshot
Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin
ExecStart=%h/` + binary + `
NoNewPrivileges=yes
`

// timer runs often enough that, with usageTTL, a snapshot's figures stay under 15 minutes old.
const timer = `[Unit]
Description=Keep each ccy seat's token usage snapshot fresh

[Timer]
OnActiveSec=10s
OnUnitActiveSec=240s
AccuracySec=5s

[Install]
WantedBy=timers.target
`

// Units installs the writer's user service and timer under home. ccy owns their text, so no host
// carries a copy.
func Units(home string, runner execx.Runner) userunit.Installer {
	return userunit.Installer{Home: home, Runner: runner, Main: timerName, Binary: binary, Units: []userunit.Unit{
		{Name: serviceName, Path: unitDir + serviceName, Text: service},
		{Name: timerName, Path: unitDir + timerName, Text: timer},
	}}
}

// Deps are the command's seams.
type Deps struct {
	Lookup         func(string) (string, bool)
	Report         func(context.Context) ([]byte, error)
	Now            func() time.Time
	Stdout, Stderr io.Writer
}

// Main is the command: its exit status.
func Main(ctx context.Context, deps Deps, args []string) int {
	switch {
	case len(args) == 0:
		if err := run(ctx, deps); err != nil {
			return say(deps.Stderr, Command+": "+err.Error()+"\n", exitFailed)
		}

		return exitOK
	case len(args) == 1 && (args[0] == "-h" || args[0] == "--help"):
		return say(deps.Stdout, help, exitOK)
	default:
		return say(deps.Stderr, help, exitUsage)
	}
}

// say writes text and answers code, or a failure when the text could not be written.
func say(w io.Writer, text string, code int) int {
	if _, err := io.WriteString(w, text); err != nil {
		return exitFailed
	}

	return code
}

func run(ctx context.Context, deps Deps) error {
	runtime, found := deps.Lookup("XDG_RUNTIME_DIR")
	if !found || runtime == "" {
		return errors.New("XDG_RUNTIME_DIR is not set")
	}

	return Writer{Runtime: runtime, Report: deps.Report, Now: deps.Now}.Run(ctx)
}
