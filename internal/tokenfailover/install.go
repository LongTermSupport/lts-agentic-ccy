package tokenfailover

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Installer puts ccy's failover units under a user's home and drives that user's systemd. Home
// and Runner are its seams: a test gives it a temporary home and a fake systemctl.
type Installer struct {
	Home   string
	Runner execx.Runner
	// Lists is the lists file the engine will read, as ListsPath resolves it for the process
	// that installs; the units are written to name it.
	Lists string
}

// Status is what is known of the failover's units: whether both are installed, and what systemd
// says of the timer.
type Status = userunit.Status

func (i Installer) installer() userunit.Installer {
	return userunit.Installer{Home: i.Home, Runner: i.Runner, Units: Units(i.Lists), Main: TimerName}
}

// Enable writes the two units where they differ, reloads systemd when it wrote any, and enables
// and starts the timer. It reports whether it wrote anything.
func (i Installer) Enable(ctx context.Context) (bool, error) {
	if err := checkLists(i.Lists); err != nil {
		return false, err
	}

	return i.installer().Enable(ctx)
}

// Disable stops the timer and removes whichever units are on disk, and reports whether it found
// any.
func (i Installer) Disable(ctx context.Context) (bool, error) { return i.installer().Disable(ctx) }

// Status says whether the units are installed and what systemd answers of the timer.
func (i Installer) Status(ctx context.Context) (Status, error) { return i.installer().Status(ctx) }
