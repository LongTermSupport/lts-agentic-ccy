// Package hostconfig holds the host's bash to applying a checkout's own config only as a person
// approved it. A session can write its checkout, so the project mounts come from
// `ccy-teams internal project-mounts`, the saved launch choices from the launcher's Go front, and a
// compose up, run or create asks `ccy-teams internal checkout-pin compose` first.
package hostconfig

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const launcher = "files/var/local/claude-yolo/claude-yolo"

var (
	mountsFile = regexp.MustCompile(`^[^#]*\.claude/ccy/mounts\b`)
	lastLaunch = regexp.MustCompile(`\.last-launch\.conf\b`)
	// A comment, or a line that only prints.
	message  = regexp.MustCompile(`^[ \t]*(?:#|echo[ \t]|printf[ \t]|print_\w+[ \t])`)
	comment  = regexp.MustCompile(`^[ \t]*#`)
	funcOpen = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\(\)[ \t]*\{[ \t]*$`)
	funcEnd  = regexp.MustCompile(`^\}[ \t]*$`)
	pinLine  = regexp.MustCompile(`^[^#]*\bcheckout-pin\b`)
	// A compose up, run or create at command position: the command "$@", a compose program, or a
	// variable whose name holds "compose", with any options before the verb.
	composeStart = regexp.MustCompile(`^[^#]*?(?:^[ \t]*|[;&|(!][ \t]*|\b(?:then|do|else|if|while|until|exec|command|time)[ \t]+)` +
		`(?:"\$@"|podman-compose|docker-compose|(?:docker|podman)[ \t]+compose|"?\$\{?\w*[Cc][Oo][Mm][Pp][Oo][Ss][Ee]\w*(?:\[@\])?\}?"?)` +
		`(?:[ \t]+--?[\w-]+(?:[ \t=]+[^\s;&|-][^\s;&|]*)?)*[ \t]+(?:up|run|create)\b`)
	shellLine = regexp.MustCompile(`^#!.*\b(?:bash|sh)\b`)
)

// namesSavedChoices says whether a line uses a checkout's saved launch choices. cc keeps a file of
// the same name in the host's ~/.claude, which no checkout holds.
func namesSavedChoices(line string) bool {
	if message.MatchString(line) {
		return false
	}
	code, _, _ := strings.Cut(line, "#")
	for _, at := range lastLaunch.FindAllStringIndex(code, -1) {
		before := code[:at[0]]
		if !strings.HasSuffix(before, "HOME/.claude/") && !strings.HasSuffix(before, "~/.claude/") {
			return true
		}
	}
	return false
}

// judge returns the numbers of the lines that apply a checkout's config with nobody asked.
func judge(text string) []int {
	var found []int
	unpinned := false
	for i, line := range strings.Split(text, "\n") {
		number := i + 1
		if !comment.MatchString(line) && mountsFile.MatchString(line) || namesSavedChoices(line) {
			found = append(found, number)
		}
		switch {
		case funcOpen.MatchString(line):
			unpinned = true
		case funcEnd.MatchString(line):
			unpinned = false
		case unpinned && !comment.MatchString(line) && composeStart.MatchString(line):
			found = append(found, number)
		}
		if pinLine.MatchString(line) {
			unpinned = false
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

var passing = []string{
	`# a comment naming .claude/ccy/mounts is not code`,
	`PROJECT_MOUNTS=$(ccy-teams internal project-mounts)`,
	`echo "  ✗ .claude/ccy/.last-launch.conf  (contains token names)" >&2`,
	`printf '%s\n' "$_name" >"$HOME/.claude/.last-launch.conf"`,
	`cat ~/.claude/.last-launch.conf`,
	`print_error "the .last-launch.conf is unreadable"`,
	`saved=$("$SCRIPT_DIR/claude-yolo" --read-launch-config "$PWD" "$mode")`,
	`fixture_compose_pinned() {
    local restore_start=false
    ccy-teams internal checkout-pin compose "$restore_start" || return 1
    if "$@" up -d; then
        return 0
    fi
}`,
	`fixture_compose_words() {
    echo "Run '$compose_cmd up -d' manually when ready"
    printf '%s\n' "Then run: podman-compose up -d"
    ccy_compose_up podman-compose podman-compose
    podman-compose ps -q
    podman compose -f compose.yaml ps
}`,
	`fixture_after_the_function() {
    :
}
podman-compose up -d`,
}

var failing = []string{
	`    mounts_file=".claude/ccy/mounts"`,
	`    mapfile -t lines <.claude/ccy/mounts`,
	`    cat >.claude/ccy/.last-launch.conf <<<"LAST_NETWORK=\"x\""`,
	`    local config_file="$1/.last-launch.conf"`,
	`fixture_compose_unpinned() {
    while true; do
        if "$@" up -d; then
            return 0
        fi
    done
}`,
	`fixture_compose_variable() {
    echo "Run '$compose_cmd up -d' when ready"
    $compose_cmd up -d
}`,
	`fixture_compose_podman_subcommand() {
    podman compose up -d
}`,
	`fixture_compose_options_before_verb() {
    docker compose -f compose.yaml --project-name proj up -d
}`,
	`fixture_pin_in_a_comment() {
    # checkout-pin is asked elsewhere
    docker-compose run web
}`,
	`fixture_pin_after_the_start() {
    podman-compose create
    ccy-teams internal checkout-pin compose "$restore_start"
}`,
}

func TestALineIsJudged(t *testing.T) {
	for want, cases := range map[bool][]string{false: passing, true: failing} {
		for _, text := range cases {
			if got := judge(text); (len(got) > 0) != want {
				t.Errorf("%q: found lines %v, want a finding: %t", text, got, want)
			}
		}
	}
}

func judged(file, text string) bool {
	if strings.HasPrefix(file, "qa/") || strings.HasPrefix(file, "CLAUDE/") {
		return false
	}
	ext := path.Ext(file)
	return ext == ".bash" || ext == ".sh" || shellLine.MatchString(text)
}

// eachShellFile calls read with every shell file of the repository outside qa and the plans, and
// fails when the launcher is not among them.
func eachShellFile(t *testing.T, read func(file, text string)) {
	t.Helper()
	root := reporoot.Dir(t)
	listed, err := bashlimits.OSGit{}.Run(context.Background(), root,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		t.Fatal(err)
	}
	sawLauncher := false
	for _, file := range strings.Split(strings.TrimRight(listed, "\x00"), "\x00") {
		info, err := os.Lstat(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		text := string(content)
		if !judged(file, text) {
			continue
		}
		sawLauncher = sawLauncher || file == launcher
		read(file, text)
	}
	if !sawLauncher {
		t.Fatal("the launcher was not judged, so this test proves nothing")
	}
}

func TestNoBashInTheRepositoryAppliesACheckoutsConfigUnapproved(t *testing.T) {
	t.Parallel()
	eachShellFile(t, func(file, text string) {
		for _, number := range judge(text) {
			t.Errorf("%s:%d: a checkout's config is applied with nobody asked", file, number)
		}
	})
}
