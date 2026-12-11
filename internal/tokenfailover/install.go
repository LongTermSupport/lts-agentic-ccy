package tokenfailover

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	systemctlBin = "systemctl"
	userFlag     = "--user"
)

// Installer puts ccy's failover units under a user's home and drives that user's systemd. Home
// and Runner are its only seams: a test gives it a temporary home and a fake systemctl.
type Installer struct {
	Home   string
	Runner execx.Runner
	// Lists is the lists file the engine will read, as ListsPath resolves it for the process
	// that installs; the units are written to name it.
	Lists string
}

// Status is what is known of the failover's units: whether both are installed, and what systemd
// says of the timer.
type Status struct {
	Installed bool
	Enabled   string
	Active    string
}

func (i Installer) unitDir() string { return filepath.Join(i.Home, userUnitDir) }

func (i Installer) check() error {
	if !filepath.IsAbs(i.Home) {
		return fmt.Errorf("the home %q is not absolute: the units would land under whoever's working directory ran this", i.Home)
	}

	return nil
}

// Enable writes the two units where they differ, reloads systemd when it wrote any, and enables
// and starts the timer. It reports whether it wrote anything. A second run writes nothing and
// reloads nothing, and still makes sure the timer is enabled and running.
func (i Installer) Enable(ctx context.Context) (bool, error) {
	if err := i.check(); err != nil {
		return false, err
	}

	if err := checkLists(i.Lists); err != nil {
		return false, err
	}

	if err := os.MkdirAll(i.unitDir(), 0o700); err != nil {
		return false, fmt.Errorf("make %s: %w", i.unitDir(), err)
	}

	changed := false

	for _, u := range Units(i.Lists) {
		wrote, err := i.write(u)
		if err != nil {
			return changed, err
		}

		changed = changed || wrote
	}

	if changed {
		if err := i.systemctl(ctx, "daemon-reload"); err != nil {
			return changed, err
		}
	}

	return changed, i.systemctl(ctx, "enable", "--now", TimerName)
}

// write puts one unit's text at its path unless it is already exactly there.
func (i Installer) write(u Unit) (bool, error) {
	path := filepath.Join(i.Home, u.Path)

	have, err := rootfs.ReadFile(path)
	if err == nil && string(have) == u.Text {
		return false, nil
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", path, err)
	}

	if err := rootfs.WriteFile(path, []byte(u.Text), 0o600); err != nil {
		return false, fmt.Errorf("write %s: %w", path, err)
	}

	// A rewrite keeps the mode the file already had, and a process umask can only loosen what is
	// asked for, so the mode is set outright.
	if err := rootfs.Chmod(path, 0o600); err != nil {
		return false, fmt.Errorf("chmod %s: %w", path, err)
	}

	return true, nil
}

// Disable stops and disables the timer when its file is there, removes whichever units are on
// disk and reloads systemd, and reports whether it found any. A half-installed pair (a write that
// failed between the two units, or one removed by hand) is cleared the same way. A host that
// never enabled the failover has nothing to remove, which is not an error.
func (i Installer) Disable(ctx context.Context) (bool, error) {
	if err := i.check(); err != nil {
		return false, err
	}

	present := i.present()
	if len(present) == 0 {
		return false, nil
	}

	for _, u := range present {
		if u.Name != TimerName {
			continue
		}

		if err := i.systemctl(ctx, "disable", "--now", TimerName); err != nil {
			return true, err
		}
	}

	for _, u := range present {
		path := filepath.Join(i.Home, u.Path)
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return true, fmt.Errorf("remove %s: %w", path, err)
		}
	}

	return true, i.systemctl(ctx, "daemon-reload")
}

// present is the units that are on disk.
func (i Installer) present() []Unit {
	var out []Unit

	for _, u := range Units(i.Lists) {
		if _, err := rootfs.Stat(filepath.Join(i.Home, u.Path)); err == nil {
			out = append(out, u)
		}
	}

	return out
}

// installed says whether both units are on disk.
func (i Installer) installed() bool { return len(i.present()) == len(Units(i.Lists)) }

// Status says whether the units are installed and what systemd answers of the timer. systemd
// answers "disabled" and "inactive" with a non-zero exit, which is an answer here, not a failure;
// only a systemctl that cannot run at all is an error.
func (i Installer) Status(ctx context.Context) (Status, error) {
	if err := i.check(); err != nil {
		return Status{}, err
	}

	enabled, err := i.answer(ctx, "is-enabled")
	if err != nil {
		return Status{}, err
	}

	active, err := i.answer(ctx, "is-active")
	if err != nil {
		return Status{}, err
	}

	return Status{Installed: i.installed(), Enabled: enabled, Active: active}, nil
}

func (i Installer) answer(ctx context.Context, verb string) (string, error) {
	res, err := i.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{userFlag, verb, TimerName}})

	// systemd prints a word on stdout for disabled, inactive and failed; a non-zero exit with
	// nothing there (a user manager that is not running) is not an answer.
	var refused *execx.ExitError
	if err != nil && (!errors.As(err, &refused) || strings.TrimSpace(string(res.Stdout)) == "") {
		return "", fmt.Errorf("%s %s %s %s: %w", systemctlBin, userFlag, verb, TimerName, err)
	}

	return strings.TrimSpace(string(res.Stdout)), nil
}

func (i Installer) systemctl(ctx context.Context, args ...string) error {
	args = append([]string{userFlag}, args...)

	if _, err := i.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: args}); err != nil {
		return fmt.Errorf("%s %s: %w", systemctlBin, strings.Join(args, " "), err)
	}

	return nil
}
