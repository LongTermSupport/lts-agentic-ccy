// Package bootunits is the text of the user units that finish a machine restart: the restore, the
// set-going unit and the post-boot unit, and the restore's passphrase drop-in. ccy owns their text
// and their ordering, so no other repository writes a copy of them (plan 00023).
package bootunits

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/compactfloor"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/unitnames"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
)

// Unit is one user unit: its name, its path under the owner's home and its text.
type Unit = userunit.Unit

// userUnitDir is where the units go, under the owner's home.
const userUnitDir = ".config/systemd/user/"

// pathLine puts ~/.local/bin on the PATH of a unit: a user manager started at boot has none of it.
const pathLine = "Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin\n"

// Options are the two values that belong to a host, not to ccy. Left zero, each writes nothing.
type Options struct {
	// PassphraseFile is the absolute path of the file the restore reads the SSH passphrase from.
	// Its contents are never read here.
	PassphraseFile string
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
		{Name: unitnames.RestoreService, Path: userUnitDir + unitnames.RestoreService, Text: restore},
		{Name: unitnames.SetGoingService, Path: userUnitDir + unitnames.SetGoingService, Text: setGoing},
		{Name: unitnames.PostBootService, Path: userUnitDir + unitnames.PostBootService, Text: postBoot},
	}

	if o.PassphraseFile != "" {
		units = append(units, Unit{
			Name: filepath.Base(unitnames.UnlockDropIn),
			Path: unitnames.UnlockDropIn,
			Text: "[Service]\nEnvironment=\"" + unitnames.UnlockFileEnv + "=" + o.PassphraseFile + "\"\n",
		})
	}

	return units, nil
}

// check refuses a value that cannot be written into a unit as it was meant.
func (o Options) check() error {
	if o.CompactFloorTokens < 0 {
		return fmt.Errorf("the compact floor %d is not a whole number of tokens of at least 1", o.CompactFloorTokens)
	}

	if o.PassphraseFile == "" {
		return nil
	}

	if !filepath.IsAbs(o.PassphraseFile) {
		return fmt.Errorf("the passphrase file %q is not absolute: the restore would look for it under whatever directory it starts in", o.PassphraseFile)
	}

	if strings.IndexFunc(o.PassphraseFile, unicode.IsControl) >= 0 {
		return fmt.Errorf("the passphrase file %q holds a control character, which would end the line in the unit", o.PassphraseFile)
	}

	if strings.ContainsAny(o.PassphraseFile, `"\`) {
		return fmt.Errorf("the passphrase file %q holds a quote or a backslash, which the unit's quoting cannot carry", o.PassphraseFile)
	}

	if strings.Contains(o.PassphraseFile, "%") {
		return fmt.Errorf("the passphrase file %q holds a %% that systemd would read as a systemd specifier", o.PassphraseFile)
	}

	return nil
}
