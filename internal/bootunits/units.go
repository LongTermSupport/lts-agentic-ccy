// Package bootunits is the text of the user units that finish a machine restart: the restore, the
// set-going unit and the post-boot unit, and the restore's passphrase drop-in. ccy owns their text
// and their ordering, so no other repository writes a copy of them (plan 00023).
package bootunits

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/compactfloor"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/unitnames"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Unit is one user unit: its name, its path under the owner's home and its text.
type Unit = userunit.Unit

// userUnitDir is where the units go, under the owner's home.
const userUnitDir = ".config/systemd/user/"

// unitPath is where a unit goes under the owner's home. It is a call, not a constant, so that a
// path which ends in a unit's name is not written out as a copy of it.
func unitPath(name string) string {
	return userUnitDir + name
}

// pathLine puts ~/.local/bin on the PATH of a unit: a user manager started at boot has none of it.
const pathLine = "Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin\n"

// Options are the two values that belong to a host, not to ccy. Left zero, each writes nothing.
type Options struct {
	// UnlockFile is the absolute path of the file the restore reads the SSH key's unlock phrase
	// from. Its contents are never read here.
	UnlockFile string
	// CompactFloorTokens is the compact floor written into the set-going unit.
	CompactFloorTokens int
}

const restore = `[Unit]
Description=Restore the ccy and cc sessions that were running at the last shutdown
Wants=` + unitnames.SetGoingService + `

[Service]
Type=oneshot
` + pathLine + `ExecStart=%h/.local/bin/ccy-sessions restore

[Install]
WantedBy=default.target
`

// setGoingHead and setGoingTail wrap the floor line, which only a host that asked for one has.
const setGoingHead = `[Unit]
Description=Set each ccy and cc session the boot's restore started going, once its prompt has drawn
After=` + unitnames.RestoreService + `

[Service]
Type=exec
`

const setGoingTail = pathLine + `ExecStart=%h/.local/bin/ccy-sessions set-going
`

// postBoot is exec, not oneshot, and waits in its main process: set-going and verify wait for
// prompts to draw, which can take minutes, and the default target must not wait on that.
const postBoot = `[Unit]
Description=Finish an unattended machine restart: restore, set going and verify the sessions it wound down
After=` + unitnames.RestoreService + `
After=` + unitnames.SetGoingService + `

[Service]
Type=exec
` + pathLine + `ExecStart=/usr/bin/bash -c 'while systemctl --user is-active --quiet ` + unitnames.SetGoingService +
	`; do sleep 5; done; exec %h/.local/bin/ccy-sessions restart-vm --post-boot'

[Install]
WantedBy=default.target
`

// Units are the three units, then the restore's drop-in when a passphrase file was asked for.
func Units(o Options) ([]Unit, error) {
	if err := o.check(); err != nil {
		return nil, err
	}

	setGoing := setGoingHead
	if o.CompactFloorTokens > 0 {
		setGoing += fmt.Sprintf("Environment=%s=%d\n", compactfloor.Env, o.CompactFloorTokens)
	}

	setGoing += setGoingTail

	units := []Unit{
		{Name: unitnames.RestoreService, Path: unitPath(unitnames.RestoreService), Text: restore},
		{Name: unitnames.SetGoingService, Path: unitPath(unitnames.SetGoingService), Text: setGoing},
		{Name: unitnames.PostBootService, Path: unitPath(unitnames.PostBootService), Text: postBoot},
	}

	if o.UnlockFile != "" {
		units = append(units, Unit{
			Name: filepath.Base(unitnames.UnlockDropIn),
			Path: unitnames.UnlockDropIn,
			Text: "[Service]\nEnvironment=\"" + unitnames.UnlockFileEnv + "=" + o.UnlockFile + "\"\n",
		})
	}

	return units, nil
}

// Installer installs the boot units under a home. The restore and the post-boot unit are enabled
// for the next boot and nothing is started: a restore started by an install would restart sessions
// that are running. Options matter to Enable only; Disable and Status ask after the same units.
type Installer struct {
	Home    string
	Runner  execx.Runner
	Options Options
}

// Status is what is known of the units.
type Status = userunit.Status

// installer is the shared installer set up for these units. A passphrase file the host stopped
// asking for leaves its drop-in on disk, so it is named stale and removed.
func (i Installer) installer(o Options) (userunit.Installer, error) {
	units, err := Units(o)
	if err != nil {
		return userunit.Installer{}, err
	}

	in := userunit.Installer{
		Home:    i.Home,
		Runner:  i.Runner,
		Units:   units,
		Main:    unitnames.RestoreService,
		Also:    []string{unitnames.PostBootService},
		NoStart: true,
	}

	if o.UnlockFile == "" {
		in.Stale = []Unit{{Name: filepath.Base(unitnames.UnlockDropIn), Path: unitnames.UnlockDropIn}}
	}

	return in, nil
}

// Enable writes the units where they differ and enables the restore and the post-boot unit.
func (i Installer) Enable(ctx context.Context) (bool, error) {
	in, err := i.installer(i.Options)
	if err != nil {
		return false, err
	}

	return in.Enable(ctx)
}

// Disable disables and removes the units, and the drop-in with its emptied directory.
func (i Installer) Disable(ctx context.Context) (bool, error) {
	in, err := i.installer(Options{})
	if err != nil {
		return false, err
	}

	return in.Disable(ctx)
}

// Status says whether the units are installed and what systemd answers of the restore.
func (i Installer) Status(ctx context.Context) (Status, error) {
	in, err := i.installer(Options{})
	if err != nil {
		return Status{}, err
	}

	return in.Status(ctx)
}

// check refuses a value that cannot be written into a unit as it was meant.
func (o Options) check() error {
	if o.CompactFloorTokens < 0 {
		return fmt.Errorf("the compact floor %d is not a whole number of tokens of at least 1", o.CompactFloorTokens)
	}

	if o.UnlockFile == "" {
		return nil
	}

	if !filepath.IsAbs(o.UnlockFile) {
		return fmt.Errorf("the passphrase file %q is not absolute: the restore would look for it under whatever directory it starts in", o.UnlockFile)
	}

	if strings.IndexFunc(o.UnlockFile, unicode.IsControl) >= 0 {
		return fmt.Errorf("the passphrase file %q holds a control character, which would end the line in the unit", o.UnlockFile)
	}

	if strings.ContainsAny(o.UnlockFile, `"\`) {
		return fmt.Errorf("the passphrase file %q holds a quote or a backslash, which the unit's quoting cannot carry", o.UnlockFile)
	}

	if strings.Contains(o.UnlockFile, "%") {
		return fmt.Errorf("the passphrase file %q holds a %% that systemd would read as a systemd specifier", o.UnlockFile)
	}

	return nil
}
