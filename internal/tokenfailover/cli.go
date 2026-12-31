package tokenfailover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Exit statuses (E24): the worst of 2, 6, 3, 1, 4, then 0.
const (
	exitOK           = 0
	exitNoHeadroom   = 1
	exitFailed       = 2
	exitRefused      = 3
	exitUnreadable   = 4
	exitEnvironment  = 5
	exitUnconfirmed  = 6
	exitUsage        = 64
	defaultMaxUsage  = 70.0
	defaultMoveAt    = 100.0
	defaultCompactAt = 85.0
	maxDurationDigit = 5
)

const (
	envMaxUsage = "CCY_TOKEN_FAILOVER_MAX_USAGE"
	envMoveAt   = "CCY_TOKEN_FAILOVER_MOVE_AT"

	envCompactAt = "CCY_TOKEN_FAILOVER_COMPACT_AT"
)

const help = `NAME
    _ccy-session-token-failover - keep declared ccy sessions on a token with usage left

SYNOPSIS
    _ccy-session-token-failover [--dry-run] [--max-usage PCT] [--move-at PCT] [--compact-at PCT]
    _ccy-session-token-failover --screen-state < capture
    _ccy-session-token-failover --usage-verdicts [--max-usage PCT] < report
    _ccy-session-token-failover -h | --help

DESCRIPTION
    Keeps every declared ccy session, and every session's restore record, on a token its
    declaration permits that has usage left. A session whose token is used up, or at --move-at,
    is moved to the next permitted token (its record rewritten, the tmux session ended and the
    restore started). It never reads a token's value. Runs in turn with the older tool: both keep
    their state in ~/.local/state/ccy/token-failover/ under one lock.

OPTIONS
    -h, --help       print this text
    -n, --dry-run    judge and say what would be done, record and change nothing
    --max-usage PCT  a token above PCT percent of a window is over (0-100; default 70;
                     CCY_TOKEN_FAILOVER_MAX_USAGE)
    --move-at PCT    a running session whose token reads PCT percent or more is moved
                     (0-100; default 100; CCY_TOKEN_FAILOVER_MOVE_AT)
    --compact-at PCT a running session whose token reads PCT percent or more is compacted while
                     it is idle, so it is rarely uncompacted at the limit (0-100; default 85;
                     CCY_TOKEN_FAILOVER_COMPACT_AT)
    --screen-state  read one tmux capture on stdin, print its input box state
    --usage-verdicts read one 'ccy --token-usage --json' report on stdin, print its verdicts

ENVIRONMENT
    CCY_TOKEN_FAILOVER_STOP_WAIT   seconds to wait for the old container to go (default 60)
    CCY_TOKEN_FAILOVER_START_WAIT  seconds to wait for the session to restart (default 300)
    CCY_TOKEN_FAILOVER_COMPACT_WAIT seconds to wait for a session to compact before it is moved
                                   (default 300); a session that cannot is left where it is
    CCY_TOKEN_FAILOVER_COOLDOWN    seconds a limited session waits before it is moved (default 480)
    CCY_TOKEN_FAILOVER_JITTER      seconds of random wait added to the cooldown (default 300)

EXIT STATUS
    0   every session is where it should be
    1   a session has no token with headroom
    2   a move failed, or was interrupted
    3   a limited session was refused (restore off, Quick Launch, another session would start,
        its screen is not ready, or it could not be compacted first: NOT-COMPACTED)
    4   the usage report is unreadable, or a token was chosen as a last resort
    5   a setting, an input file or the lock is unusable
    6   a move could not be confirmed
    64  a bad command line
`

// Mode is what a run does.
type Mode int

// The modes of the command.
const (
	ModeRun Mode = iota
	ModeHelp
	ModeScreenState
	ModeUsageVerdicts
)

// Config is the command line and environment, read.
type Config struct {
	Mode     Mode
	DryRun   bool
	MaxUsage float64
	MoveAt   float64
	// CompactAt is the reading at or above which an idle running session is compacted early.
	CompactAt float64
	StopWait  time.Duration
	StartWait time.Duration
	// CompactWait bounds how long a move waits for the session to compact first.
	CompactWait time.Duration
	Cooldown    time.Duration
	Jitter      time.Duration
}

// UsageError is a bad command line or percentage: exit 64.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

// SettingError is an unusable duration setting: exit 5.
type SettingError struct{ Msg string }

func (e *SettingError) Error() string { return e.Msg }

var (
	percentage = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	wholeSecs  = regexp.MustCompile(`^[0-9]{1,5}$`)
)

func parsePercent(text, from string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if !percentage.MatchString(text) || err != nil || value > 100 {
		return 0, &UsageError{Msg: fmt.Sprintf("%s: %q is not a percentage from 0 to 100", from, text)}
	}

	return value, nil
}

func parseSeconds(lookup func(string) (string, bool), key string, def int) (time.Duration, error) {
	text, set := lookup(key)
	if !set {
		return time.Duration(def) * time.Second, nil
	}

	if !wholeSecs.MatchString(text) {
		return 0, &SettingError{Msg: fmt.Sprintf("%s: %q is not a whole number of seconds of at most %d digits", key, text, maxDurationDigit)}
	}

	// Base ten explicitly: a leading zero is not octal.
	n, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		return 0, &SettingError{Msg: fmt.Sprintf("%s: %q is not a whole number of seconds: %v", key, text, err)}
	}

	return time.Duration(n) * time.Second, nil
}

// ParseArgs reads the command line and the environment (E1, E2, E3, E4, E5).
func ParseArgs(args []string, lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{MaxUsage: defaultMaxUsage, MoveAt: defaultMoveAt, CompactAt: defaultCompactAt}

	for _, source := range []struct {
		key string
		to  *float64
	}{{envMaxUsage, &cfg.MaxUsage}, {envMoveAt, &cfg.MoveAt}, {envCompactAt, &cfg.CompactAt}} {
		if text, set := lookup(source.key); set {
			value, err := parsePercent(text, source.key)
			if err != nil {
				return Config{}, err
			}

			*source.to = value
		}
	}

	var err error

	for _, d := range []struct {
		key string
		def int
		to  *time.Duration
	}{
		{"CCY_TOKEN_FAILOVER_STOP_WAIT", 60, &cfg.StopWait},
		{"CCY_TOKEN_FAILOVER_START_WAIT", 300, &cfg.StartWait},
		{"CCY_TOKEN_FAILOVER_COMPACT_WAIT", 300, &cfg.CompactWait},
		{"CCY_TOKEN_FAILOVER_COOLDOWN", 480, &cfg.Cooldown},
		{"CCY_TOKEN_FAILOVER_JITTER", 300, &cfg.Jitter},
	} {
		if *d.to, err = parseSeconds(lookup, d.key, d.def); err != nil {
			return Config{}, err
		}
	}

	return readOptions(cfg, args)
}

func readOptions(cfg Config, args []string) (Config, error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]

		switch name, value, hasValue := strings.Cut(arg, "="); {
		case arg == "-h" || arg == "--help":
			cfg.Mode = ModeHelp

			return cfg, nil
		case arg == "-n" || arg == "--dry-run":
			cfg.DryRun = true
		case arg == "--screen-state":
			if len(args) != 1 {
				return Config{}, &UsageError{Msg: "--screen-state takes no other argument"}
			}

			cfg.Mode = ModeScreenState
		case arg == "--usage-verdicts":
			cfg.Mode = ModeUsageVerdicts
		case name == "--max-usage" || name == "--move-at" || name == "--compact-at":
			if !hasValue && i+1 < len(args) {
				i++
				value, hasValue = args[i], true
			}

			if err := cfg.setPercent(name, value, hasValue); err != nil {
				return Config{}, err
			}
		default:
			return Config{}, &UsageError{Msg: "unknown argument " + arg}
		}
	}

	return cfg, nil
}

// setPercent reads the value of --max-usage, --move-at or --compact-at.
func (c *Config) setPercent(name, value string, given bool) error {
	if !given {
		return &UsageError{Msg: name + " needs a percentage"}
	}

	parsed, err := parsePercent(value, name)
	if err != nil {
		return err
	}

	switch name {
	case "--max-usage":
		c.MaxUsage = parsed
	case "--compact-at":
		c.CompactAt = parsed
	default:
		c.MoveAt = parsed
	}

	return nil
}

// Deps is everything outside the process the command touches, each behind a seam so a test
// fakes it: the environment, every program it runs, the clock, sleeping, chance and signals.
type Deps struct {
	Lookup     func(string) (string, bool)
	Runner     execx.Runner
	Now        func() time.Time
	Sleep      func(context.Context, time.Duration) error
	Rand       func(limit int64) (int64, error)
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Interrupts <-chan os.Signal
	// Compactor compacts a session before it is moved; nil is the production one over tmux.
	Compactor Compactor
	// Alive and Children look at the processes of a session's panes, which a move waits out.
	Alive    func(pid int) (bool, error)
	Children func(pid int) ([]int, error)
}

// sink is a writer that keeps the first error it met, so a command that could not say what it did
// does not exit 0.
type sink struct {
	w   io.Writer
	err error
}

func (s *sink) printf(format string, args ...any) {
	if s.err != nil {
		return
	}

	written, err := fmt.Fprintf(s.w, format, args...)
	if err != nil {
		s.err = fmt.Errorf("after %d bytes: %w", written, err)
	}
}

// Main is the command: its exit status.
func Main(ctx context.Context, deps Deps, args []string) int {
	out, errs := &sink{w: deps.Stdout}, &sink{w: deps.Stderr}
	code := dispatch(ctx, deps, args, out, errs)

	if code == exitOK && (out.err != nil || errs.err != nil) {
		return exitEnvironment
	}

	return code
}

func dispatch(ctx context.Context, deps Deps, args []string, out, errs *sink) int {
	cfg, err := ParseArgs(args, deps.Lookup)
	if err != nil {
		errs.printf("_ccy-session-token-failover: %v\n", err)

		var setting *SettingError
		if errors.As(err, &setting) {
			return exitEnvironment
		}

		return exitUsage
	}

	switch cfg.Mode {
	case ModeHelp:
		out.printf("%s", help)

		return exitOK
	case ModeScreenState:
		return readStdin(deps, errs, func(text string) int {
			out.printf("%s\n", screen.ClaudeState(text))

			return exitOK
		})
	case ModeUsageVerdicts:
		return readStdin(deps, errs, func(text string) int {
			report := ParseReport([]byte(text), cfg.MaxUsage, deps.Now().Unix())
			out.printf("%s\n", strings.Join(report.Lines(), "\n"))

			if !report.Usable() {
				return exitUnreadable
			}

			return exitOK
		})
	case ModeRun:
		return runSessions(ctx, deps, cfg, out, errs)
	}

	return exitUsage
}

func readStdin(deps Deps, errs *sink, then func(string) int) int {
	data, err := io.ReadAll(deps.Stdin)
	if err != nil {
		errs.printf("_ccy-session-token-failover: reading standard input: %v\n", err)

		return exitEnvironment
	}

	return then(string(data))
}
