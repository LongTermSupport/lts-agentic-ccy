package restartvm

import (
	"context"
	"fmt"
	"strings"
)

// ScheduledShutdownPath is where systemd records a shutdown or reboot another tool scheduled
// (shutdown -r +N). It is the one signal the host knows by itself: whatever else holds a reboot
// off, the operator declares.
const ScheduledShutdownPath = "/run/systemd/shutdown/scheduled"

// Host is what the reboot gate asks of the machine: whether a path exists, and the exit code of a
// declared command, which is an error when the command could not run at all.
type Host interface {
	Exists(path string) (bool, error)
	Exit(ctx context.Context, argv []string) (int, error)
}

// Gate is what the machine says about rebooting now: each reason it must wait, and each flag that
// says a reboot is wanted, which is only shown.
type Gate struct {
	Busy   []string
	Wanted []string
}

// CheckReboot asks every declared signal and the scheduled shutdown, and reports all of them, not
// the first: the table of what holds the reboot off names each. A signal that cannot be read, or a
// command that answers neither busy (0) nor clear (1), is an error, never a pass: a reboot is not
// made on a guess that nothing is in the way.
func CheckReboot(ctx context.Context, cfg RebootConfig, host Host) (Gate, error) {
	var g Gate
	paths := append([]string{ScheduledShutdownPath}, cfg.BusyPaths...)
	for _, path := range paths {
		present, err := host.Exists(path)
		if err != nil {
			return Gate{}, fmt.Errorf("%s could not be looked at: %w", path, err)
		}
		if present {
			g.Busy = append(g.Busy, busyPathReason(path))
		}
	}
	for _, argv := range cfg.BusyCommands {
		line := strings.Join(argv, " ")
		code, err := host.Exit(ctx, argv)
		if err != nil {
			return Gate{}, fmt.Errorf("the busy check %s could not run: %w", line, err)
		}
		switch code {
		case 0:
			g.Busy = append(g.Busy, "the declared check "+line+" says a reboot must wait")
		case 1:
		default:
			return Gate{}, fmt.Errorf("the busy check %s exited %d: only 0 (busy) and 1 (clear) are answers", line, code)
		}
	}
	for _, path := range cfg.WantedPaths {
		present, err := host.Exists(path)
		if err != nil {
			return Gate{}, fmt.Errorf("%s could not be looked at: %w", path, err)
		}
		if present {
			g.Wanted = append(g.Wanted, "a reboot is wanted: "+path+" exists")
		}
	}
	return g, nil
}

func busyPathReason(path string) string {
	if path == ScheduledShutdownPath {
		return "a shutdown is already scheduled by another tool (" + path + ")"
	}
	return path + " exists, so a reboot must wait"
}
