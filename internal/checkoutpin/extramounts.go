package checkoutpin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const extraMountsFile = ".config/claude-yolo/extra-mounts"

// ExtraMounts is `ccy-teams internal extra-mounts`, the launcher's: it prints the CCY_EXTRA_MOUNTS
// words of this start, the host file's and then the environment's. A start takes the environment
// of the tmux server it runs in, so only a file reaches every start of a host.
func (c Command) ExtraMounts(_ context.Context, args []string) term.ExitCode {
	if len(args) != 0 {
		return c.usage("usage: ccy-teams internal extra-mounts")
	}
	// A relative path would be read from the current directory, the checkout a container writes.
	home := c.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return c.fail(fmt.Errorf("HOME is %q, not an absolute path, so ~/%s cannot be found", home, extraMountsFile))
	}
	host, err := hostMounts(filepath.Join(home, extraMountsFile))
	if err != nil {
		return c.fail(err)
	}
	// A relaunch runs with the words the first launch exported: one already there is not added again.
	mounts := slices.Clone(host)
	for _, m := range mountWords(strings.Fields(c.Getenv("CCY_EXTRA_MOUNTS"))) {
		if !slices.ContainsFunc(host, func(h []string) bool { return slices.Equal(h, m) }) {
			mounts = append(mounts, m)
		}
	}
	words := slices.Concat(mounts...)
	if _, err := io.WriteString(c.Stdout, strings.Join(words, " ")+"\n"); err != nil {
		return c.fail(err)
	}
	return term.ExitOK
}

// hostMounts are the file's mounts, each judged as CCY_EXTRA_MOUNTS is and its source on the host.
// No file is no mount.
func hostMounts(file string) ([][]string, error) {
	text, err := os.ReadFile(filepath.Clean(file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out [][]string
	for line := range strings.Lines(string(text)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, err := extraWritable(line); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, m := range mountWords(strings.Fields(line)) {
			if src := boundPath(m); src != "" {
				if _, err := os.Stat(src); err != nil {
					return nil, fmt.Errorf("%s names %s, which cannot be mounted: %w", file, src, err)
				}
			}
			out = append(out, m)
		}
	}
	return out, nil
}

// mountWords groups the words into mounts: a flag with its value, joined to it or the next word.
// A word that is no mount flag stands alone, for the judge of the words to refuse.
func mountWords(words []string) [][]string {
	var out [][]string
	for i := 0; i < len(words); i++ {
		if slices.Contains([]string{"-v", "--volume", "--mount"}, words[i]) && i+1 < len(words) {
			out = append(out, words[i:i+2])
			i++
			continue
		}
		out = append(out, words[i:i+1])
	}
	return out
}

// boundPath is the host path a mount binds, read-only or not, or "" for one that binds none (a
// named volume, a tmpfs).
func boundPath(mount []string) string {
	flag, value, joined := extraFlag(mount[0])
	if !joined && len(mount) > 1 {
		value = mount[1]
	}
	if flag == "-v" {
		if src := strings.Split(value, ":")[0]; strings.HasPrefix(src, "/") {
			return src
		}
		return ""
	}
	for field := range strings.SplitSeq(value, ",") {
		for _, key := range []string{"src=", "source="} {
			if path, ok := strings.CutPrefix(field, key); ok && strings.HasPrefix(path, "/") {
				return path
			}
		}
	}
	return ""
}
