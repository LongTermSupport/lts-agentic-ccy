// Package userunit puts ccy's user units under a user's home and drives that user's systemd: the
// one installer every ccy unit goes through, so the writing, reloading and enabling of a unit is
// said once.
package userunit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	systemctlBin = "systemctl"
	userFlag     = "--user"
)

// Unit is one user unit: its name, its path under the owner's home and its text.
type Unit struct {
	Name, Path, Text string
}

// Installer installs a set of units. Home and Runner are its seams: a test gives it a temporary
// home and a fake systemctl. Main names the unit that is enabled and started, and asked of
// Status: a timer for a oneshot, the service itself for a long-running one.
type Installer struct {
	Home   string
	Runner execx.Runner
	Units  []Unit
	Main   string
	// Binary is the path under Home of the program the units run; when set, Enable refuses to
	// write units that would run nothing.
	Binary string
	// RestartRunning makes Enable restart Main if it is running, for a long-running service whose
	// process must pick up a new binary. A timer is left off it: a restart re-arms its clock, and
	// ccy-sessions restore enables the failover timer on every restore.
	RestartRunning bool
	// Requires, when set, is asked before anything is written: a service that cannot work without
	// something else on the host is refused with the reason, not installed to fail every restart.
	Requires func(ctx context.Context) error
	// Also names further units enabled with Main, in the same call.
	Also []string
	// NoStart enables the units for the next boot and starts none of them, and disables without
	// stopping: for units that run a restart that is, or may be, under way.
	NoStart bool
	// Stale are units that must not be on disk: Enable removes each, and its drop-in directory when
	// that is left empty. A value a host stopped asking for must not outlive the asking.
	Stale []Unit
}

// Status is what is known of the units: whether all are installed, and what systemd says of the
// enabled one.
type Status struct {
	Installed bool
	Enabled   string
	Active    string
}

func (i Installer) check() error {
	if !filepath.IsAbs(i.Home) {
		return fmt.Errorf("the home %q is not absolute: the units would land under whoever's working directory ran this", i.Home)
	}

	return nil
}

// Enable writes the units where they differ, reloads systemd when it wrote any, and enables and
// starts the named unit. It reports whether it wrote anything. A second run writes nothing and
// reloads nothing, and still makes sure the unit is enabled and running.
func (i Installer) Enable(ctx context.Context) (bool, error) {
	if err := i.check(); err != nil {
		return false, err
	}

	if i.Requires != nil {
		if err := i.Requires(ctx); err != nil {
			return false, err
		}
	}

	if i.Binary != "" {
		path := filepath.Join(i.Home, i.Binary)
		if _, err := rootfs.Stat(path); err != nil {
			return false, fmt.Errorf("the unit would run %s, which cannot be found (%w): install it first, or the unit fails every restart", path, err)
		}
	}

	changed, err := i.put(ctx)
	if err != nil {
		return changed, err
	}

	if i.NoStart {
		return changed, i.systemctl(ctx, append([]string{"enable", i.Main}, i.Also...)...)
	}

	// enable --now leaves a unit that is already running as it is, so a running process would carry
	// on with the old text, or the old binary after an upgrade; a unit that is not running is left
	// for enable to start.
	if i.RestartRunning {
		if err := i.systemctl(ctx, "try-restart", i.Main); err != nil {
			return changed, err
		}
	}

	return changed, i.systemctl(ctx, "enable", "--now", i.Main)
}

// put makes the files what they should be: each unit written where it differs, each stale unit
// removed, and systemd reloaded when any of that changed anything. It reports whether it did.
func (i Installer) put(ctx context.Context) (bool, error) {
	for _, u := range i.Units {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(i.Home, u.Path)), 0o700); err != nil {
			return false, fmt.Errorf("make the directory of %s: %w", u.Path, err)
		}
	}

	changed := false

	for _, u := range i.Units {
		wrote, err := i.write(u)
		if err != nil {
			return changed, err
		}

		changed = changed || wrote
	}

	for _, u := range i.Stale {
		removed, err := i.remove(u)
		if err != nil {
			return changed, err
		}

		changed = changed || removed
	}

	if changed {
		if err := i.systemctl(ctx, "daemon-reload"); err != nil {
			return changed, err
		}
	}

	return changed, nil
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

// Disable stops and disables the named unit when its file is there, removes whichever units are on
// disk and reloads systemd, and reports whether it found any. A half-installed set (a write that
// failed between two units, or one removed by hand) is cleared the same way. A host that never
// enabled the units has nothing to remove, which is not an error.
func (i Installer) Disable(ctx context.Context) (bool, error) {
	if err := i.check(); err != nil {
		return false, err
	}

	present := i.present()

	stale := i.onDisk(i.Stale)
	if len(present) == 0 && len(stale) == 0 {
		return false, nil
	}

	if err := i.disableEnabled(ctx, present); err != nil {
		return true, err
	}

	for _, u := range append(present, stale...) {
		if _, err := i.remove(u); err != nil {
			return true, err
		}
	}

	return true, i.systemctl(ctx, "daemon-reload")
}

// disableEnabled disables the enabled units whose files are on disk: Main alone, stopped with it,
// or with NoStart every one of them and none stopped.
func (i Installer) disableEnabled(ctx context.Context, present []Unit) error {
	var names []string

	for _, u := range present {
		if u.Name == i.Main || (i.NoStart && slices.Contains(i.Also, u.Name)) {
			names = append(names, u.Name)
		}
	}

	if len(names) == 0 {
		return nil
	}

	if i.NoStart {
		return i.systemctl(ctx, append([]string{"disable"}, names...)...)
	}

	return i.systemctl(ctx, "disable", "--now", i.Main)
}

// remove deletes a unit's file when it is there, and its directory when that is a drop-in directory
// the removal left empty. A directory that holds anything else stays: it is not ours.
func (i Installer) remove(u Unit) (bool, error) {
	path := filepath.Join(i.Home, u.Path)

	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}

		return false, fmt.Errorf("remove %s: %w", path, err)
	}

	dir := filepath.Dir(path)
	if !strings.HasSuffix(dir, ".d") {
		return true, nil
	}

	if err := os.Remove(dir); err != nil && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) && !errors.Is(err, fs.ErrNotExist) {
		return true, fmt.Errorf("remove the drop-in directory %s: %w", dir, err)
	}

	return true, nil
}

// present is the units that are on disk.
func (i Installer) present() []Unit {
	return i.onDisk(i.Units)
}

// onDisk is those of the units whose file is there.
func (i Installer) onDisk(units []Unit) []Unit {
	var out []Unit

	for _, u := range units {
		if _, err := rootfs.Stat(filepath.Join(i.Home, u.Path)); err == nil {
			out = append(out, u)
		}
	}

	return out
}

// Status says whether the units are installed and what systemd answers of the enabled one.
// systemd answers "disabled" and "inactive" with a non-zero exit, which is an answer here, not a
// failure; only a systemctl that cannot run at all is an error.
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

	return Status{Installed: len(i.present()) == len(i.Units), Enabled: enabled, Active: active}, nil
}

func (i Installer) answer(ctx context.Context, verb string) (string, error) {
	res, err := i.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{userFlag, verb, i.Main}})

	// systemd prints a word on stdout for disabled, inactive and failed; a non-zero exit with
	// nothing there (a user manager that is not running) is not an answer.
	var refused *execx.ExitError
	if err != nil && (!errors.As(err, &refused) || strings.TrimSpace(string(res.Stdout)) == "") {
		return "", fmt.Errorf("%s %s %s %s: %w", systemctlBin, userFlag, verb, i.Main, err)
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
