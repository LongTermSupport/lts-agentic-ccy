package tokenfailover

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Installer puts ccy's failover units under a user's home and drives that user's systemd. Home
// and Runner are its only seams: a test gives it a temporary home and a fake systemctl.
type Installer struct {
	Home   string
	Runner execx.Runner
}

// Status is what is known of the failover's units: whether both are installed, and what systemd
// says of the timer.
type Status = userunit.Status

func (i Installer) installer() userunit.Installer {
	return userunit.Installer{Home: i.Home, Runner: i.Runner, Units: Units(), Main: TimerName}
}

// Enable writes the two units where they differ, reloads systemd when it wrote any, and enables
// and starts the timer. It reports whether it wrote anything.
func (i Installer) Enable(ctx context.Context) (bool, error) { return i.installer().Enable(ctx) }

// Disable stops the timer and removes whichever units are on disk, and reports whether it found
// any.
func (i Installer) Disable(ctx context.Context) (bool, error) { return i.installer().Disable(ctx) }

// Status says whether the units are installed and what systemd answers of the timer.
func (i Installer) Status(ctx context.Context) (Status, error) { return i.installer().Status(ctx) }
