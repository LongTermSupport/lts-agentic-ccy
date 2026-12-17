package sessions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/bootunits"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdBootUnits names the subcommand that installs the units that finish a machine restart
// (plan 00023).
const cmdBootUnits = "boot-units"

const (
	flagUnlockFile   = "--ssh-passphrase-file"
	flagCompactFloor = "--compact-floor-tokens"
)

// bootUnits installs, removes or reports the restore, set-going and post-boot user units. ccy owns
// their text and ordering, so a host carries no copy; the two values that are the host's own come
// in as flags of enable. Enabling starts nothing.
func (a *App) bootUnits(ctx context.Context, args []string) term.ExitCode {
	if len(args) == 0 {
		return a.unitVerb(ctx, nil, cmdBootUnits, nil)
	}

	opts, err := bootUnitsOptions(args[0], args[1:])
	if err != nil {
		return a.usageError(cmdBootUnits + ": " + err.Error())
	}

	return a.unitVerb(ctx, args[:1], cmdBootUnits, func(home string) unitInstaller {
		return bootunits.Installer{Home: home, Runner: a.Runner, Options: opts}
	})
}

// bootUnitsOptions reads the flags that follow an action. Only enable takes any.
func bootUnitsOptions(action string, rest []string) (bootunits.Options, error) {
	var opts bootunits.Options

	if action != verbEnable {
		if len(rest) > 0 {
			return opts, fmt.Errorf("%s takes no argument after %s", cmdBootUnits, action)
		}

		return opts, nil
	}

	for i := 0; i < len(rest); i++ {
		name, value, next, err := flagAt(rest, i)
		if err != nil {
			return opts, err
		}

		i = next

		switch name {
		case flagUnlockFile:
			if value == "" {
				return opts, fmt.Errorf("%s needs a path: an empty one would remove the drop-in a host relies on", name)
			}

			opts.UnlockFile = value
		case flagCompactFloor:
			if opts.CompactFloorTokens, err = wholeTokens(value); err != nil {
				return opts, err
			}
		default:
			return opts, fmt.Errorf("%q is not a flag of enable (%s, %s)", name, flagUnlockFile, flagCompactFloor)
		}
	}

	return opts, nil
}

// flagAt reads rest[i] as --name=value or as --name with its value in the next argument, and says
// where the flag ended.
func flagAt(rest []string, i int) (name, value string, last int, err error) {
	name, value, hasValue := strings.Cut(rest[i], "=")
	if !strings.HasPrefix(name, "--") {
		return "", "", i, fmt.Errorf("unexpected argument %q", rest[i])
	}

	if hasValue {
		return name, value, i, nil
	}

	if i+1 >= len(rest) {
		return "", "", i, fmt.Errorf("%s needs a value", name)
	}

	return name, rest[i+1], i + 1, nil
}

// wholeTokens reads a compact floor: a whole number of tokens, at least 1.
func wholeTokens(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, errors.New(flagCompactFloor + " needs a whole number of tokens of at least 1, not " + strconv.Quote(value))
	}

	return n, nil
}
