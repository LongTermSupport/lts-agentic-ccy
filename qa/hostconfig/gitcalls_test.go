package hostconfig

import (
	"path"
	"slices"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"
)

// The bash ccy ships. It runs git on a checkout a session can write, whose config can name
// programs git runs and can move git to another directory. Every git command there, each nested
// one on its own, sets the two hardening keys among git's global options; outside the subcommands
// that only read, it also pins the repository. Not seen: git named by a variable, and git inside
// eval, bash -c, a heredoc's text or a wrapper function.
const shipped = "files/"

var (
	hardening = map[string]string{"core.fsmonitor": "false", "core.hookspath": "/dev/null"}
	wrappers  = []string{"command", "exec", "time", "env", "nice", "timeout", "nohup", "sudo", "xargs"}
	unpinned  = []string{"rev-parse", "config", "remote", "--version"}
)

// spelled is a word with its quoting removed and each expansion written as "$".
func spelled(parts []syntax.WordPart) string {
	var text strings.Builder
	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			text.WriteString(strings.ReplaceAll(part.Value, `\`, ""))
		case *syntax.SglQuoted:
			text.WriteString(part.Value)
		case *syntax.DblQuoted:
			text.WriteString(spelled(part.Parts))
		default:
			text.WriteString("$")
		}
	}
	return text.String()
}

// gitAt is where a command's words run git: first, or behind a wrapper word. -1 is nowhere.
func gitAt(words []string) int {
	if len(words) == 0 {
		return -1
	}
	if path.Base(words[0]) == "git" {
		return 0
	}
	if !slices.Contains(wrappers, words[0]) {
		return -1
	}
	for at := 1; at < len(words); at++ {
		if words[0] == "command" && (words[at] == "-v" || words[at] == "-V") {
			return -1
		}
		if path.Base(words[at]) == "git" {
			return at
		}
	}
	return -1
}

// hardened says whether one git command, its words after "git" and the variables set for it, is
// as the package comment requires.
func hardened(words, variables []string) bool {
	set := map[string][]string{}
	pins := slices.Clone(variables)
	subcommand := ""
	for at := 0; at < len(words) && subcommand == ""; at++ {
		option, value, joined := strings.Cut(words[at], "=")
		switch {
		case option == "-c" && at+1 < len(words):
			at++
			key, setting, _ := strings.Cut(words[at], "=")
			set[strings.ToLower(key)] = append(set[strings.ToLower(key)], setting)
		case option == "-C":
			at++
		case option == "--git-dir" || option == "--work-tree":
			pins = append(pins, map[string]string{"--git-dir": "GIT_DIR", "--work-tree": "GIT_WORK_TREE"}[option])
			if !joined {
				at++
			}
		case option == "--no-pager" || option == "--no-optional-locks":
		default:
			subcommand = option + value
		}
	}
	for key, want := range hardening {
		if !slices.Equal(set[key], []string{want}) {
			return false
		}
	}
	if slices.Contains(unpinned, subcommand) {
		return true
	}
	for _, pin := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"} {
		if !slices.Contains(pins, pin) {
			return false
		}
	}
	return true
}

// judgeGit returns how many git commands a file holds and the lines of those not hardened.
func judgeGit(t *testing.T, name, text string) (int, []uint) {
	t.Helper()
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	calls := 0
	var found []uint
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok {
			return true
		}
		words := make([]string, len(call.Args))
		for i, word := range call.Args {
			words[i] = spelled(word.Parts)
		}
		at := gitAt(words)
		if at < 0 {
			return true
		}
		var variables []string
		for _, assign := range call.Assigns {
			variables = append(variables, assign.Name.Value)
		}
		// env takes its variables as words.
		for _, word := range words[:at] {
			if variable, _, ok := strings.Cut(word, "="); ok {
				variables = append(variables, variable)
			}
		}
		calls++
		if !hardened(words[at+1:], variables) {
			found = append(found, call.Pos().Line())
		}
		return true
	})
	return calls, found
}

const (
	flags = `-c core.fsmonitor=false -c core.hooksPath=/dev/null`
	pins  = `--git-dir="$PWD/.git/." --work-tree="$PWD" ` + flags
)

var hardenedCalls = []string{
	`tracked=$(GIT_COMMON_DIR="$PWD/.git/." git ` + pins + ` ls-files "$ccy_dir" 2>&1)`,
	`GIT_DIR="$repo/.git" GIT_COMMON_DIR="$repo/.git/." GIT_WORK_TREE="$repo" git ` + flags + ` -C "$repo" ls-files -z`,
	`env GIT_DIR=a GIT_COMMON_DIR=a GIT_WORK_TREE=b git ` + flags + ` ls-files`,
	`url=$(git -C "$repo_path" ` + flags + ` config --get remote.origin.url 2>&1)`,
	`if probe=$(LC_ALL=C git -C "$project" ` + flags + ` rev-parse --git-dir 2>&1); then first=$(git ` + flags + ` remote); fi`,
	`command git ` + flags + ` --version`,
	`command -v git`,
	`type -P git`,
	`print_error "Not in a git repository root directory (git status will not work)"`,
	`local filter_cmd="git filter-repo --invert-paths"`,
	`echo "  The agent is mounted; git inside signs with every key it holds."`,
	`# git status`,
}

var unhardenedCalls = []string{
	`if ! tracked=$(git ls-files "$ccy_dir" 2>&1); then return 1; fi`,
	`if git check-ignore -q "$file"; then return 0; fi`,
	`git -c core.fsmonitor=false status --porcelain`,
	`tracked=$(git ` + flags + ` ls-files "$ccy_dir" 2>&1)`,
	`tracked=$(git --git-dir="$PWD/.git/." ` + flags + ` ls-files "$ccy_dir" 2>&1)`,
	`tracked=$(git ` + pins + ` ls-files "$ccy_dir" 2>&1)`,
	`GIT_DIR="$repo/.git" GIT_WORK_TREE="$repo" git ` + flags + ` -C "$repo" ls-files -z`,
	`LANG=C git status --porcelain`,
	`url=$(git -C "$repo_path" config --get remote.origin.url)`,
	`git -c core.fsmonitor=true -c core.hooksPath=/dev/null rev-parse HEAD`,
	`git ` + flags + ` -c core.FSMonitor=x rev-parse HEAD`,
	`git rev-parse ` + flags,
	`git ls-files "$(git ` + flags + ` rev-parse --show-prefix)"`,
	`X="$(git ` + flags + ` rev-parse HEAD)" git ls-files`,
	`command git rev-parse HEAD`,
	`exec git rev-parse HEAD`,
	`time git rev-parse HEAD`,
	`env -u X git rev-parse HEAD`,
	`nice -n 19 git rev-parse HEAD`,
	`timeout "$t" git rev-parse HEAD`,
	`sudo -u u git rev-parse HEAD`,
	`X="a b" command git rev-parse HEAD`,
	`/usr/bin/git rev-parse HEAD`,
	`\git rev-parse HEAD`,
	`"git" rev-parse HEAD`,
	`cd -- "$kept" && git fetch`,
	`wc -c < <(git ls-files -z)`,
}

func TestAGitCommandIsJudged(t *testing.T) {
	t.Parallel()
	for want, cases := range map[bool][]string{false: hardenedCalls, true: unhardenedCalls} {
		for _, text := range cases {
			if _, found := judgeGit(t, "case", text); (len(found) > 0) != want {
				t.Errorf("%q: found lines %v, want a finding: %t", text, found, want)
			}
		}
	}
}

func TestTheShippedBashRunsGitHardened(t *testing.T) {
	t.Parallel()
	calls := 0
	eachShellFile(t, func(file, text string) {
		if !strings.HasPrefix(file, shipped) {
			return
		}
		held, found := judgeGit(t, file, text)
		calls += held
		for _, line := range found {
			t.Errorf("%s:%d: run git with %s before the subcommand, and outside %v pin the repository "+
				"with --git-dir, --work-tree and GIT_COMMON_DIR=", file, line, flags, unpinned)
		}
	})
	if calls == 0 {
		t.Fatalf("no git command was read under %s, so this test proves nothing", shipped)
	}
}
