package tokenfailover

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
)

// launcherPart is a record's arguments up to the bare -- that hands the rest to claude.
func launcherPart(args []string) []string {
	if i := slices.Index(args, "--"); i >= 0 {
		return args[:i]
	}

	return args
}

// tokenArgs are the names the launcher arguments give with --token, in order; malformed is a
// --token with no name after it.
func tokenArgs(args []string) ([]string, bool) {
	own := launcherPart(args)

	var names []string

	for i := 0; i < len(own); i++ {
		switch {
		case own[i] == "--token":
			if i+1 >= len(own) || strings.HasPrefix(own[i+1], "-") {
				return names, true
			}

			i++
			names = append(names, own[i])
		case strings.HasPrefix(own[i], "--token="):
			value := strings.TrimPrefix(own[i], "--token=")
			if value == "" {
				return names, true
			}

			names = append(names, value)
		}
	}

	return names, false
}

// withToken is args with the one --token's name changed, in whichever form it was written.
func withToken(args []string, to string) []string {
	out := slices.Clone(args)
	stop := len(launcherPart(out))

	for i := 0; i < stop; i++ {
		switch {
		case out[i] == "--token" && i+1 < stop:
			out[i+1] = to

			return out
		case strings.HasPrefix(out[i], "--token="):
			out[i] = "--token=" + to

			return out
		}
	}

	return out
}

var tokenFileName = regexp.MustCompile(`^(.+)\.([0-9]{4}-[0-9]{2}-[0-9]{2})\.token$`)

// earliestTokenFile is the date of the earliest `<token>.<date>.token` file in the token pool: a
// token is usable while that date is after today (E14). found is false when the pool holds none.
func earliestTokenFile(pool, token string) (string, bool, error) {
	entries, err := os.ReadDir(pool)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("read the token pool %s: %w", pool, err)
	}

	earliest := ""

	for _, entry := range entries {
		match := tokenFileName.FindStringSubmatch(entry.Name())
		if match == nil || match[1] != token {
			continue
		}

		if earliest == "" || match[2] < earliest {
			earliest = match[2]
		}
	}

	return earliest, earliest != "", nil
}
