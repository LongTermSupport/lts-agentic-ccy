// Package cachecap keeps a container's package caches (npm, pip, composer) under one size limit:
// it sums the cache directories, and above the limit prunes each with its own tool's command. It
// reports every failure and retries at the next check, and never stops the session it runs beside.
// The directories are each tool's default under HOME, which is where the tool's prune command
// acts too while the image sets none of their cache-directory variables (npm_config_cache,
// PIP_CACHE_DIR, COMPOSER_CACHE_DIR, XDG_CACHE_HOME).
package cachecap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// LimitSetting names the environment variable that overrides the limit, in mebibytes.
const LimitSetting = "CCY_CACHE_LIMIT_MIB"

const (
	defaultLimitMiB = 1024
	mebibyte        = 1 << 20
	prefix          = "ccy-cache-cap: "
)

// limitText is a whole number of mebibytes from 1 to 9999999 (about ten tebibytes): never zero,
// never a word for "unlimited".
var limitText = regexp.MustCompile(`^[1-9][0-9]{0,6}$`)

// ParseLimit is the limit in bytes of the setting's text: the default when it is empty, else a
// whole number of mebibytes. Anything else is refused, naming the setting.
func ParseLimit(text string) (int64, error) {
	if text == "" {
		return defaultLimitMiB * mebibyte, nil
	}
	if !limitText.MatchString(text) {
		return 0, fmt.Errorf("%s=%q is not a cache limit: a whole number of mebibytes, at least 1, never unlimited", LimitSetting, text)
	}
	mib, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s=%q is not a cache limit: %w", LimitSetting, text, err)
	}
	return mib * mebibyte, nil
}

// Cache is one package cache: its directory, and the argv of its own tool's prune command.
type Cache struct {
	Name  string
	Dir   string
	Prune []string
}

// DefaultCaches are the caches of the tools a session container may run, under a home.
func DefaultCaches(home string) []Cache {
	return []Cache{
		{Name: "npm", Dir: filepath.Join(home, ".npm"), Prune: []string{"npm", "cache", "clean", "--force"}},
		{Name: "pip", Dir: filepath.Join(home, ".cache", "pip"), Prune: []string{"pip", "cache", "purge"}},
		{Name: "composer", Dir: filepath.Join(home, ".cache", "composer"), Prune: []string{"composer", "clear-cache"}},
	}
}

// Capper holds the caches under Limit bytes.
type Capper struct {
	Runner   execx.Runner
	LookPath func(name string) (string, error)
	Err      io.Writer
	Limit    int64
	Caches   []Cache
}

// size is the bytes the regular files under dir hold, 0 when it is absent. A file a tool removes
// while the walk runs is not an error.
func size(dir string) (int64, error) {
	var sum int64
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		sum += info.Size()
		return nil
	})
	return sum, err
}

// say reports one line, and is the error of not being able to.
func (c *Capper) say(format string, args ...any) error {
	var p term.Printer
	p.Print(c.Err, prefix+fmt.Sprintf(format, args...)+"\n")
	return p.Err()
}

// installed is the caches whose tool is on the path: a cache without its tool cannot be pruned
// and is no business of the cap.
func (c *Capper) installed() []Cache {
	var caches []Cache
	for _, cache := range c.Caches {
		if _, err := c.LookPath(cache.Prune[0]); err == nil {
			caches = append(caches, cache)
		}
	}
	return caches
}

// total is the bytes the caches hold, and every look that failed.
func total(caches []Cache) (int64, error) {
	var sum int64
	var errs []error
	for _, cache := range caches {
		n, err := size(cache.Dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s cache %s: %w", cache.Name, cache.Dir, err))
			continue
		}
		sum += n
	}
	return sum, errors.Join(errs...)
}

// Once checks the caches and, over the limit, prunes each with its own tool until they are under
// it. Every failure is reported and returned, so the next check retries.
func (c *Capper) Once(ctx context.Context) error {
	caches := c.installed()
	sum, err := total(caches)
	if err != nil {
		return errors.Join(err, c.say("%v", err))
	}
	if sum <= c.Limit {
		return nil
	}
	var errs []error
	for _, cache := range caches {
		if sum <= c.Limit {
			break
		}
		held, err := size(cache.Dir)
		if err != nil || held == 0 {
			continue
		}
		if err := c.prune(ctx, cache); err != nil {
			errs = append(errs, err, c.say("%v", err))
			continue
		}
		if sum, err = total(caches); err != nil {
			errs = append(errs, err, c.say("%v", err))
			break
		}
	}
	if sum > c.Limit {
		err := fmt.Errorf("the caches hold %d MiB, still over the limit of %d MiB", sum/mebibyte, c.Limit/mebibyte)
		errs = append(errs, err, c.say("%v", err))
	}
	return errors.Join(errs...)
}

func (c *Capper) prune(ctx context.Context, cache Cache) error {
	res, err := c.Runner.Run(ctx, execx.Cmd{Name: cache.Prune[0], Args: cache.Prune[1:]})
	switch {
	case err != nil:
		return fmt.Errorf("%s prune (%s) failed: %w", cache.Name, strings.Join(cache.Prune, " "), err)
	case res.ExitCode != 0:
		return fmt.Errorf("%s prune (%s) failed: exit %d", cache.Name, strings.Join(cache.Prune, " "), res.ExitCode)
	}
	return nil
}

// Watch checks once at start and again at every tick until the context ends. A check that failed
// has said so; Watch carries on and the next tick retries.
func (c *Capper) Watch(ctx context.Context, ticks <-chan time.Time) error {
	for {
		if err := c.Once(ctx); err != nil {
			if sayErr := c.say("will retry at the next check"); sayErr != nil {
				return sayErr
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticks:
		}
	}
}
