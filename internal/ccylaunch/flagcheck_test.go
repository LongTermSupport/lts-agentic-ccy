package ccylaunch

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// suspectFlags is what the launcher's own loop would judge: the loop is cut out of the real
// launcher and run over args, of which the first beforeSeparator come before a `--` ("" when there
// is none). The flags it prints are the ones ccy would check against `claude --help`.
func suspectFlags(t *testing.T, beforeSeparator string, args ...string) string {
	t.Helper()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	inner := between(t, launcher, "\nsuspect_flags=()\n", "\ndone\n")
	script := "CLAUDE_ARGS_BEFORE_SEPARATOR=$1\nshift\nCLAUDE_ARGS=(\"$@\")\nsuspect_flags=()\n" + inner +
		"\ndone\nprintf '%s' \"${suspect_flags[*]}\"\n"

	if beforeSeparator != "" {
		if n, err := strconv.Atoi(beforeSeparator); err != nil || n > len(args) {
			t.Fatalf("a count of %q past the end of %d arguments is a broken case, not a launcher answer", beforeSeparator, len(args))
		}
	}

	got := runBash(t, script, append([]string{beforeSeparator}, args...)...)
	if got.code != 0 {
		t.Fatalf("the loop failed (%d): %q", got.code, got.stderr)
	}

	return got.stdout
}

// ccy checks every --flag meant for claude against claude --help before any container work, and
// only the arguments before a `--` are judged: the ones after it are forwarded raw. They once went
// into the same array and were judged too, so the third of three back-to-back headless launches was
// refused for flags that were all after the `--`.
func TestOnlyTheFlagsBeforeTheSeparatorAreJudged(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		before string
		args   []string
		want   string
	}{
		"with no separator every flag is judged":            {"", []string{"--foo", "--model", "haiku"}, "--foo --model"},
		"flags after the separator are not judged":          {"1", []string{"--foo", "--input-format", "stream-json", "--verbose", "--model", "haiku"}, "--foo"},
		"a separator with nothing before it judges nothing": {"0", []string{"--input-format", "stream-json", "--verbose"}, ""},
		"a flag with a value is judged by its name":         {"", []string{"--bar=1"}, "--bar"},
		"only the first equals sign ends the name":          {"", []string{"--bar=a=b"}, "--bar"},
		"a value that is not a flag is not judged":          {"", []string{"haiku", "-x", "-p"}, ""},
		"every flag before the separator is kept, in order": {"3", []string{"--one", "two", "--three", "--four"}, "--one --three"},
		"no arguments judge nothing":                        {"", nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := suspectFlags(t, tc.before, tc.args...); got != tc.want {
				t.Fatalf("judged %q, want %q", got, tc.want)
			}
		})
	}
}

// Help text with no usage line is no help: both the host's and the image's help are dropped
// unless one starts a line with Usage:, so an answer that is not the help does not stand in for it.
func TestHelpTextWithNoUsageLineIsNoHelp(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	const dropped = `grep -q '^Usage:' <<< "$claude_help" || claude_help=""`

	if got := strings.Count(launcher, dropped); got != 2 {
		t.Fatalf("%d places drop help with no usage line, want 2 (the host's and the image's)", got)
	}
}
