package sessions

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// restartGuestsFile is where the operator declares the LXC guests a restart reaches, one a line:
// "<name> lxc-attach <user>" or "<name> ssh <target>". The host cannot discover which guests carry
// sessions, so a guest that is not declared is never touched, and no file declares none.
const restartGuestsFile = "restart-vm-guests"

// guestToolName is the session tool inside a guest that answers the wind-down contract.
const guestToolName = "ccy-sessions"

// restartConfigPath is where one of restart-vm's declarations lives, in the operator's own
// configuration directory.
func (a *App) restartConfigPath(file string) (string, error) {
	if dir := a.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "ccy", file), nil
	}
	home := a.Getenv("HOME")
	if home == "" {
		return "", errors.New("neither XDG_CONFIG_HOME nor HOME is set, so the restart declarations cannot be found")
	}
	return filepath.Join(home, ".config", "ccy", file), nil
}

// readRestartDeclaration is the text of one declaration. A file that is not there declares
// nothing; one that cannot be read is an error, so nothing declared is silently left out.
func (a *App) readRestartDeclaration(file string) (path, text string, err error) {
	path, err = a.restartConfigPath(file)
	if err != nil {
		return "", "", err
	}
	data, err := rootfs.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("the declaration %s could not be read: %w", path, err)
	}
	return path, string(data), nil
}

// guestContract reads the declaration and returns the contract over the guests it names. A file
// that is not there declares no guest; one that cannot be read or placed is an error, so a guest
// is never silently left out of a restart.
func (a *App) guestContract() (restartvm.Contract, error) {
	path, text, err := a.readRestartDeclaration(restartGuestsFile)
	if err != nil {
		return restartvm.Contract{}, err
	}
	guests, err := restartvm.ParseGuests(text)
	if err != nil {
		return restartvm.Contract{}, fmt.Errorf("the guest declaration %s: %w", path, err)
	}
	return restartvm.Contract{
		Run:        a.Runner,
		Guests:     guests,
		Command:    guestToolName,
		Wait:       defaultWindDownWait,
		VerifyWait: verifyWait,
	}, nil
}
