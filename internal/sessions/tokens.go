package sessions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokens"
)

// TokenReader is how a ccy record's --token is judged (fedora-desktop#283): the file a launch
// would start on, found as the launcher finds it, and that file's usage, read with the launch's
// own reader (ccylaunch.Front.TokenUsability, which _ccy-token-usable runs).
type TokenReader interface {
	// LaunchFile is the token file a launch given --token token starts on, and false when there
	// is none.
	// A token file or pool that could not be looked at is an error, never "none".
	LaunchFile(token string) (string, bool, error)
	// Shadowed is the other files of the pool that carry the name, which a launch does not read
	// (the earliest-dated wins), by file name.
	Shadowed(token string) ([]string, error)
	// Usability is the usage left on the token in file, asked of the API unless the cache holds
	// a fresh answer, as the launch asks it.
	Usability(ctx context.Context, file string) ccylaunch.Usability
}

// launchTokens is the TokenReader over ccy's own token pool and usage reader.
type launchTokens struct {
	front ccylaunch.Front
}

// LaunchFile is the launcher's choice for a pool name given as --token (claude-yolo, "Token
// name provided"): the first <pool>/<name>.*.token in byte order, a regular file. A value with
// a slash is no pool name (restore refuses it as token-not-a-name) and names nothing here.
func (l launchTokens) LaunchFile(token string) (string, bool, error) {
	names, err := l.poolFiles(token)
	if err != nil || len(names) == 0 {
		return "", false, err
	}
	file := filepath.Join(l.front.TokenDir(), names[0])
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("could not look at the token file %s: %w", file, err)
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}
	return file, true, nil
}

// poolFiles is the pool's file names for the name token, in byte order, which is the order a
// launch takes the first of. None when the pool is absent or token has a slash.
func (l launchTokens) poolFiles(token string) ([]string, error) {
	if strings.Contains(token, "/") {
		return nil, nil
	}
	entries, err := os.ReadDir(l.front.TokenDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the token pool %s: %w", l.front.TokenDir(), err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, token+".") && strings.HasSuffix(n, tokens.Suffix) && len(n) > len(token)+len(tokens.Suffix) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Shadowed is every file of the name after the first, the ones a launch never reads.
func (l launchTokens) Shadowed(token string) ([]string, error) {
	names, err := l.poolFiles(token)
	if err != nil || len(names) < 2 {
		return nil, err
	}
	return names[1:], nil
}

// Usability reads the usage as the launch does: fetched unless the cache holds a fresh answer.
func (l launchTokens) Usability(ctx context.Context, file string) ccylaunch.Usability {
	return l.front.TokenUsability(ctx, file, true)
}

// The words restore --check and the manifest give a record whose --token would stop its launch.
const (
	whyTokenMissing     = "token-missing"
	whyTokenExpired     = "token-expired"
	whyTokenUsedUp      = "token-used-up"
	whyTokenCheckFailed = "token-check-failed"
)

// tokenRefusal judges a record's --token as its unattended launch would, ccy's and cc's alike (cc
// starts on the same pool's file, lts-agentic-ccy#118): a token that is gone, has expired, has
// no usage left, or whose usage check fails stops the launch, or leaves it nothing to run on,
// and the plan says why. Usage that cannot be read does not stop the launch, so the plan is
// restorable and note says so. A record with no --token is not judged here.
func (a *App) tokenRefusal(ctx context.Context, rec registry.Record, file string) restorePlan {
	token, found := registry.RecordedToken(rec.Args)
	if !found {
		return restorePlan{}
	}
	kept := keptAt(file)
	launch, found, err := a.Tokens.LaunchFile(token)
	if err != nil {
		return restorePlan{why: whyTokenCheckFailed, sentence: "its --token " + token + " could not be looked at (" +
			err.Error() + "), and the launch stops when its token cannot be read" + kept}
	}
	if !found {
		return restorePlan{why: whyTokenMissing, sentence: "its --token " + token +
			" names no token file in the pool, so its launch would stop at once. Declare it with a token that exists" + kept}
	}
	if base := filepath.Base(launch); !tokens.IsValid(base, a.Now()) {
		return restorePlan{why: whyTokenExpired, sentence: "its token file " + base +
			" has expired or expires today, and renewing it needs a person at a browser: ccy --update-token=" + token + kept}
	}
	shadowed, err := a.Tokens.Shadowed(token)
	if err != nil {
		return restorePlan{why: whyTokenCheckFailed, sentence: "its --token " + token + " could not be looked at (" +
			err.Error() + "), and the launch stops when its token cannot be read" + kept}
	}
	note := shadowNote(token, shadowed)
	u := a.Tokens.Usability(ctx, launch)
	switch u.State {
	case ccylaunch.UsageUsedUp:
		return restorePlan{why: whyTokenUsedUp, sentence: "its token " + token + " has no usage left (" + u.Explain(a.Now()) +
			"), and with nobody to choose another its launch would stop. Check again once it clears, or declare it with another token" + kept}
	case ccylaunch.UsageFault:
		return restorePlan{why: whyTokenCheckFailed, sentence: "the usage left on its token " + token + " could not be checked (" +
			u.Reason + "), and the launch stops when its usage check fails" + kept}
	case ccylaunch.UsageUnknown:
		note = strings.TrimSpace("the usage left on its token " + token + " could not be read (" + u.Reason +
			"); the launch starts on it anyway, so it counts as restorable. " + note)
	case ccylaunch.UsageLeft:
	}
	return restorePlan{note: note}
}

// shadowNote says which files of the pool a launch of the name token does not read, since the
// earliest-dated file wins: "" when no file is shadowed. cc-token prints the same fact at the
// seat's own start, on a stderr nobody reads at a reboot.
func shadowNote(token string, shadowed []string) string {
	if len(shadowed) == 0 {
		return ""
	}
	return fmt.Sprintf("its token %s has %d other pool file(s) that its launch does not read: %s. The earliest-dated file is the one used; remove the one you do not want.",
		token, len(shadowed), strings.Join(shadowed, " "))
}

// newLaunchTokens is the production TokenReader: ccy's launch front over this process's
// environment and the App's runner.
func (a *App) newLaunchTokens() TokenReader {
	return launchTokens{front: ccylaunch.Front{
		Environ: os.Environ(), LookPath: exec.LookPath, Runner: a.Runner, Stdout: a.Stderr, Stderr: a.Stderr,
	}}
}
