package restartvm

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Route is how the machine is rebooted. There are two and both are orderly: the machine's own
// systemd shutdown from inside it, or an outside command the operator declared. Nothing cuts
// the power, and a new route is a new review against that.
type Route string

const (
	// RouteInVM is `systemctl reboot` from inside the machine: systemd stops the user manager,
	// which stops the rootless containers within their stop timeout, so the stop is the quiesce.
	RouteInVM Route = "in-vm"
	// RouteOutsideHook is the command the operator declared, for a machine that cannot reboot
	// itself. It is used only when declared, never guessed.
	RouteOutsideHook Route = "outside-hook"
)

// Routes names every route there is.
func Routes() []string { return []string{string(RouteInVM), string(RouteOutsideHook)} }

// RouteOf is the route the declaration chooses: the hook when one is declared, else the in-VM one.
func RouteOf(cfg RebootConfig) Route {
	if cfg.Hook != nil {
		return RouteOutsideHook
	}
	return RouteInVM
}

type commandRebooter struct {
	run  execx.Runner
	argv []string
}

// Reboot runs the route's command, which returns once the reboot is queued.
func (c commandRebooter) Reboot(ctx context.Context) error {
	if _, err := c.run.Run(ctx, execx.Cmd{Name: c.argv[0], Args: c.argv[1:]}); err != nil {
		return fmt.Errorf("the reboot (%s) failed: %w", strings.Join(c.argv, " "), err)
	}
	return nil
}

// RebooterFor is the Rebooter of the declared route. The in-VM command is exactly
// `systemctl reboot`: no force flag, so systemd's own orderly shutdown runs.
func RebooterFor(cfg RebootConfig, run execx.Runner) Rebooter {
	if RouteOf(cfg) == RouteOutsideHook {
		return commandRebooter{run: run, argv: cfg.Hook}
	}
	return commandRebooter{run: run, argv: []string{"systemctl", "reboot"}}
}

// SystemHost is the Host of this machine: paths looked at on its file system and commands run
// through the runner.
type SystemHost struct{ Run execx.Runner }

// Exists is whether the path is there; one that is not is false with no error, and one that cannot
// be looked at is an error.
func (SystemHost) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Exit is the declared command's exit code; a command that could not run at all is an error.
func (h SystemHost) Exit(ctx context.Context, argv []string) (int, error) {
	res, err := h.Run.Run(ctx, execx.Cmd{Name: argv[0], Args: argv[1:]})
	if err == nil {
		return 0, nil
	}
	if execx.ExitedNonZero(err) {
		return res.ExitCode, nil
	}
	return 0, err
}

// SystemdCalendar expands a calendar expression with systemd's own `systemd-analyze calendar`, so
// the host never parses one. It reads the answer in UTC, the same on every machine.
type SystemdCalendar struct{ Run execx.Runner }

// utcLayout is how systemd-analyze prints a time when it runs with TZ=UTC.
const utcLayout = "Mon 2006-01-02 15:04:05 UTC"

// Elapses is the n starts of the expression at or after base. An expression that never elapses
// has none. Output it does not recognise is an error: a time read in the wrong zone would put a
// window in the wrong place.
func (c SystemdCalendar) Elapses(ctx context.Context, calendar string, base time.Time, n int) ([]time.Time, error) {
	res, err := c.Run.Run(ctx, execx.Cmd{
		Name: "systemd-analyze",
		Args: []string{"calendar", "--iterations=" + strconv.Itoa(n), "--base-time=" + base.UTC().Format(time.RFC3339), calendar},
		Env:  []string{"TZ=UTC"},
	})
	if err != nil {
		return nil, fmt.Errorf("systemd-analyze calendar %q: %w", calendar, err)
	}
	var starts []time.Time
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		label, value, found := strings.Cut(strings.TrimSpace(line), ": ")
		if !found || (label != "Next elapse" && !strings.HasPrefix(label, "Iteration #")) {
			continue
		}
		if value == "n/a" || value == "never" {
			continue
		}
		at, err := time.Parse(utcLayout, value)
		if err != nil {
			return nil, fmt.Errorf("systemd-analyze calendar %q printed %q, which is not a UTC time: %w", calendar, value, err)
		}
		starts = append(starts, at)
	}
	return starts, nil
}
