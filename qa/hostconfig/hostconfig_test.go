// Package hostconfig holds the host's bash to applying a checkout's own config only as a person
// approved it. A session can write its checkout, so the project mounts come from
// `ccy-teams internal project-mounts` and a refusal stops the launch, the saved launch choices come
// from the launcher's Go front, and a compose up, run or create asks
// `ccy-teams internal checkout-pin compose` first.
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

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const launcher = "files/var/local/claude-yolo/claude-yolo"

var (
	// The declaration by its path, or by its name under a directory held in a variable.
	mountsPath = regexp.MustCompile(`(?:\.claude/ccy|^\$\w+(?:/ccy)?)/mounts\b`)
	lastLaunch = regexp.MustCompile(`\.last-launch\.conf\b`)
	slashes    = regexp.MustCompile(`/(?:\.?/)+`)
	shellLine  = regexp.MustCompile(`^#!.*\b(?:bash|sh)\b`)
)

// namesSavedChoices says whether a path is a checkout's saved launch choices. cc keeps a file of
// the same name in the host's ~/.claude, which no checkout holds.
func namesSavedChoices(value string) bool {
	for _, at := range lastLaunch.FindAllStringIndex(value, -1) {
		before := value[:at[0]]
		if !strings.HasSuffix(before, "$HOME/.claude/") && !strings.HasSuffix(before, "~/.claude/") {
			return true
		}
	}
	return false
}

// printsOnly says whether a command's arguments are a message and no path it uses, when its
// output reaches a person.
func printsOnly(words []string) bool {
	if len(words) == 0 || slices.Contains(words, "-v") {
		return false
	}
	return words[0] == "echo" || words[0] == "printf" || strings.HasPrefix(words[0], "print_")
}

// valueIn is the part of a node whose output the script uses as a value: a substitution, the
// left of a pipe, or a statement whose standard output goes to a file.
func valueIn(node syntax.Node) syntax.Node {
	switch node := node.(type) {
	case *syntax.CmdSubst, *syntax.ProcSubst:
		return node
	case *syntax.BinaryCmd:
		if node.Op == syntax.Pipe || node.Op == syntax.PipeAll {
			return node.X
		}
	case *syntax.Stmt:
		for _, redirect := range node.Redirs {
			switch redirect.Op {
			case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.RdrAll, syntax.AppAll:
				if redirect.N == nil || redirect.N.Value == "1" {
					return node
				}
			}
		}
	}
	return nil
}

// operand is where the first word that is no option, option's value or expansion stands.
func operand(words []string, known ...string) int {
	for i := 0; i < len(words); i++ {
		switch word := words[i]; {
		case strings.HasPrefix(word, "-"):
			if !strings.Contains(word, "=") && i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") &&
				!slices.Contains(known, words[i+1]) {
				i++
			}
		case strings.HasPrefix(word, "$"):
		default:
			return i
		}
	}
	return -1
}

// startsCompose says whether a command may bring a compose project's containers up: the command
// "$@", a compose program, an engine's compose, or a variable named for one of these.
func startsCompose(words []string) bool {
	verbs := []string{"up", "run", "create"}
	for _, at := range commandsAt(words) {
		word, rest := words[at], words[at+1:]
		program, variable := path.Base(word), ""
		if strings.HasPrefix(word, "$") {
			variable = strings.ToLower(word)
		}
		switch {
		case program == "podman-compose", program == "docker-compose", word == "$@",
			strings.Contains(variable, "compose"):
		case program == "podman", program == "docker", program == "container_cmd",
			strings.Contains(variable, "engine"), strings.Contains(variable, "container"):
			sub := operand(rest, "compose")
			if sub < 0 || rest[sub] != "compose" {
				continue
			}
			rest = rest[sub+1:]
		default:
			continue
		}
		if verb := operand(rest, verbs...); verb >= 0 && slices.Contains(verbs, rest[verb]) {
			return true
		}
	}
	return false
}

func asksThePin(words []string) bool {
	at := runsAt(words, "ccy-teams")
	return at >= 0 && len(words) > at+3 && slices.Equal(words[at+1:at+4], []string{"internal", "checkout-pin", "compose"})
}

// stops says whether a statement leaves the script or function with a failure.
func stops(stmt *syntax.Stmt) bool {
	switch command := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		words := wordsOf(command)
		return len(words) > 0 && (words[0] == "exit" || words[0] == "return") && (len(words) == 1 || words[1] != "0")
	case *syntax.Block:
		return len(command.Stmts) > 0 && stops(command.Stmts[len(command.Stmts)-1])
	}
	return false
}

// judge returns the numbers of the lines that apply a checkout's config with nobody asked.
func judge(t *testing.T, name, text string) []uint {
	t.Helper()
	var found []uint
	messages := map[*syntax.Word]bool{}
	stopped := map[syntax.Command]bool{}
	used := map[*syntax.CallExpr]bool{}
	walkShell(t, name, text, func(node syntax.Node, line uint, in *scope) {
		if value := valueIn(node); value != nil {
			syntax.Walk(value, func(inner syntax.Node) bool {
				if call, ok := inner.(*syntax.CallExpr); ok {
					used[call] = true
				}
				return true
			})
		}
		switch node := node.(type) {
		case *syntax.BinaryCmd:
			if node.Op == syntax.OrStmt && stops(node.Y) {
				stopped[node.X.Cmd] = true
			}
		case *syntax.CallExpr:
			words := wordsOf(node)
			if !used[node] && printsOnly(words) {
				for _, argument := range node.Args {
					messages[argument] = true
				}
			}
			switch {
			case runsAt(words, "load_project_mounts") >= 0:
				if !stopped[node] {
					found = append(found, line)
				}
			case asksThePin(words):
				in.pinned = true
			case !in.pinned && startsCompose(words):
				found = append(found, line)
			}
		case *syntax.Word:
			value := slashes.ReplaceAllString(spelled(node.Parts), "/")
			if mountsPath.MatchString(value) || !messages[node] && namesSavedChoices(value) {
				found = append(found, line)
			}
		}
	})
	slices.Sort(found)
	return slices.Compact(found)
}

var passing = []string{
	`# a comment naming .claude/ccy/mounts is not code`,
	`PROJECT_MOUNTS=$(ccy-teams internal project-mounts) # not .claude/ccy/mounts`,
	`echo "  ✗ .claude/ccy/.last-launch.conf  (contains token names)" >&2`,
	`printf '%s\n' "$_name" >"$HOME/.claude/.last-launch.conf"`,
	`cat ~/.claude/.last-launch.conf`,
	`cat "${HOME}/.claude/.last-launch.conf"`,
	`print_error "the .last-launch.conf is unreadable"`,
	`echo "no .last-launch.conf yet" 2>/dev/null`,
	`saved=$("$SCRIPT_DIR/claude-yolo" --read-launch-config "$PWD" "$mode")`,
	`fixture_compose_pinned() {
    local restore_start=false
    ccy-teams internal checkout-pin compose "$restore_start" || return 1
    if "$@" "${pinned[@]}" up -d; then
        return 0
    fi
}`,
	`ccy-teams internal checkout-pin compose false && container_cmd compose up -d`,
	`fixture_compose_words() {
    echo "Run '$compose_cmd up -d' manually when ready"
    printf '%s\n' "Then run: podman-compose up -d"
    ccy_compose_up podman-compose podman-compose
    ccy_compose_up "$compose_cmd" "${compose_words[@]}"
    podman-compose ps -q
    podman compose -f compose.yaml ps
    container_cmd run --rm image
    command -v podman-compose
}`,
	`load_project_mounts || exit 1`,
	`load_project_mounts || { print_error "the mounts were refused"; return 1; }`,
}

var failing = []string{
	`    mounts_file=".claude/ccy/mounts"`,
	`    mapfile -t lines <.claude/ccy/mounts`,
	`cat .claude/ccy/"mounts"`,
	`cat .claude//ccy/./mounts`,
	`cat "$dir/mounts"`,
	`cat "$dir/ccy/mounts"`,
	`x="#" cat .claude/ccy/mounts`,
	`echo "${y#z}" >.claude/ccy/mounts`,
	`cat "${file:-.claude/ccy/mounts}"`,
	`    cat >.claude/ccy/.last-launch.conf <<<"LAST_NETWORK=\"x\""`,
	`    local config_file="$1/.last-launch.conf"`,
	`echo x >.claude/ccy/.last-launch.conf`,
	`printf '%s' "$(<.claude/ccy/.last-launch.conf)"`,
	`cat "$X_HOME/.claude/.last-launch.conf"`,
	"config=$(printf '%s/.last-launch.conf' \"$1\")\ncat \"$config\"",
	"config=$(\n  echo \"$1/.last-launch.conf\"\n)",
	`read -r config < <(echo .claude/ccy/.last-launch.conf)`,
	`echo "$dir/.last-launch.conf" | xargs cat`,
	`printf -v config '%s/.last-launch.conf' "$1"`,
	`printf '%s\n' "$dir/.last-launch.conf" >list`,
	`{ echo "$dir/.last-launch.conf"; } >list`,
	`config=$(bash -c 'echo .claude/ccy/.last-launch.conf')`,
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
	`podman-compose up -d`,
	`podman compose up -d`,
	`docker compose -f compose.yaml --project-name proj up -d`,
	`"$CONTAINER_ENGINE" compose up -d`,
	`container_cmd compose up`,
	`"$@" "${pinned[@]}" up -d`,
	`sudo podman-compose up`,
	`env podman-compose up`,
	`nohup podman-compose up`,
	`timeout 5 podman-compose up`,
	`X=1 podman-compose up`,
	`if a; then b; elif "$@" up; then c; fi`,
	`{ "$@" up; }`,
	"podman-compose \\\n  up -d",
	`f-g:h() { podman-compose up; }`,
	`function f { podman-compose up; }`,
	"f () # why\n{\n  podman-compose up\n}",
	`bash -c 'podman-compose up'`,
	`fixture_pin_in_a_comment() {
    # checkout-pin is asked elsewhere
    docker-compose run web
}`,
	`echo checkout-pin; podman-compose up`,
	`ccy-teams internal checkout-pin compose-files a b; podman-compose up`,
	"a() { ccy-teams internal checkout-pin compose false; }\nb() { podman-compose up; }",
	`fixture_pin_after_the_start() {
    podman-compose create
    ccy-teams internal checkout-pin compose "$restore_start"
}`,
	`load_project_mounts`,
	`load_project_mounts || print_error "carrying on"`,
	`load_project_mounts || return 0`,
}

func TestAScriptIsJudged(t *testing.T) {
	t.Parallel()
	for want, cases := range map[bool][]string{false: passing, true: failing} {
		for _, text := range cases {
			if got := judge(t, "case", text); (len(got) > 0) != want {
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
		for _, number := range judge(t, file, text) {
			t.Errorf("%s:%d: a checkout's config is applied with nobody asked", file, number)
		}
	})
}
