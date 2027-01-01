// Package enginerun holds every engine run or create in the repository's bash to the session limit
// set. A container made without the set is not given the session's cgroup parent, process limit
// and memory cap: pass "${CCY_LIMIT_ARGS[@]}", which ccy_container_limits fills
// (lib/container-limits.bash), among the command's options.
package enginerun

import (
	"context"
	"fmt"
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

const (
	set      = `"${CCY_LIMIT_ARGS[@]}"`
	launcher = "files/var/local/claude-yolo/claude-yolo"
)

var (
	// An engine run or create at command position on a line: line start, or after ; & | ( ! or a
	// shell keyword, past any VAR=value prefixes.
	onLine = regexp.MustCompile(`(?m)^(?:[^\n#]*?(?:[;|&(!]|\b(?:then|do|else|elif|exec|if|while|until|time|env|command)\b))?[ \t]*(?:[A-Za-z_][A-Za-z0-9_]*=(?:"[^"\n]*"|'[^'\n]*'|[^ \t\n;|&]*)[ \t]+)*(?:exec[ \t]+)?(?:podman|docker|container_cmd|ccy_agent_container|"?\$\{?[A-Za-z_]*ENGINE[A-Za-z_]*\}?"?)[ \t]+(?:container[ \t]+)?(?:run|create)\b`)
	// The command's own name in the syntax tree, whatever its assignments hold.
	engineName = regexp.MustCompile(`^"?(?:podman|docker|container_cmd|ccy_agent_container|ccy_network_policy_launch|\$\{?[A-Za-z_]*ENGINE[A-Za-z_]*(?::-[a-z]+)?\}?)"?$`)
	shellLine  = regexp.MustCompile(`^#!.*\b(?:bash|sh)\b`)
)

// passesSet reads on to the set, across continued lines, stopping at a newline, ;, &&, || or #.
func passesSet(rest string) bool {
	for i := 0; i < len(rest); i++ {
		switch s := rest[i:]; {
		case strings.HasPrefix(s, set):
			return true
		case strings.HasPrefix(s, "\\\n"):
			i++
		case s[0] == '\n', s[0] == '#', s[0] == ';', strings.HasPrefix(s, "&&"), strings.HasPrefix(s, "||"):
			return false
		}
	}
	return false
}

// judge returns the lines of the runs without the set, as read line by line and from the syntax
// tree together.
func judge(text string) ([]int, error) {
	var found []int
	for _, m := range onLine.FindAllStringIndex(text, -1) {
		if !passesSet(text[m[1]:]) {
			found = append(found, 1+strings.Count(text[:m[0]], "\n"))
		}
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return nil, fmt.Errorf("parse as bash: %w", err)
	}
	word := func(w *syntax.Word) string { return text[w.Pos().Offset():w.End().Offset()] }
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) < 2 || !engineName.MatchString(word(call.Args[0])) {
			return true
		}
		verb := call.Args[1:]
		if word(verb[0]) == "container" {
			verb = verb[1:]
		}
		if len(verb) == 0 || (word(verb[0]) != "run" && word(verb[0]) != "create") {
			return true
		}
		if !slices.ContainsFunc(call.Args, func(w *syntax.Word) bool { return word(w) == set }) {
			found = append(found, int(call.Args[0].Pos().Line()))
		}
		return true
	})
	slices.Sort(found)
	return slices.Compact(found), nil
}

var passing = []string{
	`container_cmd run --rm "${CCY_LIMIT_ARGS[@]}" "$IMAGE_NAME"`,
	`TOKEN="$t" ccy_agent_container run $DOCKER_FLAGS --rm "${CCY_LIMIT_ARGS[@]}" \
    "$IMAGE_NAME"`,
	`container_cmd ps --quiet`,
	`podman ps --quiet`,
	`"$CONTAINER_ENGINE" "$@"`,
	`echo "podman run --rm alpine"`,
	`CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm "${CCY_LIMIT_ARGS[@]}" \
    --name "$CONTAINER_NAME" \
    "$IMAGE_NAME" || container_rc=$?`,
	`podman run -it --rm \
    "${CCY_LIMIT_ARGS[@]}" "$IMAGE"`,
	`if claude_help=$(container_cmd run --rm "${CCY_LIMIT_ARGS[@]}" --entrypoint claude "$IMAGE" --help 2>&1); then :; fi`,
	`GH_TOKEN="$gh_token" container_cmd run -it --rm "${CCY_LIMIT_ARGS[@]}" \
    --entrypoint claude "$IMAGE" setup-token 2>&1 | tee "$out"`,
	`probe="$(container_cmd run --rm "${CCY_LIMIT_ARGS[@]}" --entrypoint claude "$1" --version 2>&1)"`,
	`podman ps --filter label=ccy=true --format '{{.Names}}'`,
	`podman-compose ps`,
	`echo "podman run --rm --network $NET alpine wget -q -O- http://example.com"`,
	`echo "Running: $CONTAINER_ENGINE run --rm --entrypoint claude \"$IMAGE\" setup-token"`,
	`if ! pgrep -f "${CONTAINER_ENGINE} run.*--name[= ]${name}$" >/dev/null; then :; fi`,
	`# a comment that says (podman run x) is not a run`,
}

var failing = []string{
	`container_cmd run --rm "$IMAGE_NAME"`,
	`container_cmd run --rm "${CCY_LIMIT_ARGS[*]}" "$IMAGE_NAME"`,
	`ccy_agent_container run --rm "$IMAGE_NAME"`,
	`"$CONTAINER_ENGINE" run --rm "$IMAGE_NAME"`,
	`podman run --rm "$IMAGE_NAME"`,
	`docker run --rm "$IMAGE_NAME"`,
	`$CONTAINER_ENGINE run --rm "$IMAGE_NAME"`,
	`"${CONTAINER_ENGINE}" run --rm "$IMAGE_NAME"`,
	`"${CONTAINER_ENGINE:-podman}" run --rm "$IMAGE_NAME"`,
	`ccy_network_policy_launch run --rm "$IMAGE_NAME"`,
	`if ! container_cmd run \
    --name "$n" "$IMAGE_NAME"; then :; fi`,
	`podman run -it --rm --name "$NAME" --label ccy=true "$IMAGE" claude`,
	`CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm \
    --name "$CONTAINER_NAME" \
    --label ccy=true \
    "$IMAGE_NAME" \
    "${CCY_AGENT_CMD[@]}" || container_rc=$?`,
	`"$CONTAINER_ENGINE" run -d "$IMAGE"`,
	`${ENGINE} create "$IMAGE"`,
	`exec docker container run -it \
    "$IMAGE"`,
	`if claude_help=$(container_cmd run --rm --entrypoint claude "$IMAGE" --help 2>&1); then :; fi`,
	`if ! container_cmd run \
    --name "$temp_name" \
    --entrypoint sh "$IMAGE" -c 'npm install -g x'; then :; fi`,
	`GH_TOKEN="$gh_token" container_cmd run -it --rm \
    --entrypoint claude "$IMAGE" setup-token 2>&1 | tee "$out"`,
	`probe="$(container_cmd run --rm --entrypoint claude "$1" --version 2>&1)"`,
	`echo hi && podman run -i "$IMAGE"`,
	`podman run -it "$IMAGE"; podman run "${CCY_LIMIT_ARGS[@]}" x`,
	`podman run -it "$IMAGE" && podman run "${CCY_LIMIT_ARGS[@]}" x`,
	`podman run -it "$IMAGE"  # TODO add "${CCY_LIMIT_ARGS[@]}"`,
	`podman run -it --pids-limit -1 "$IMAGE"`,
	`podman run -it --pids-limit max "$IMAGE"`,
	// A pids limit alone, without the memory caps and the slice.
	`CLAUDE_CODE_OAUTH_TOKEN="$T" ccy_agent_container run $DOCKER_FLAGS --rm --pids-limit "$CCY_PIDS_LIMIT" \
    --name "$CONTAINER_NAME" \
    "$IMAGE_NAME" || container_rc=$?`,
	`podman run -it --rm \
    --pids-limit=16384 "$IMAGE"`,
	`if claude_help=$(container_cmd run --rm --pids-limit "$CCY_PIDS_LIMIT" --entrypoint claude "$IMAGE" --help 2>&1); then :; fi`,
	`podman run -d --pids-limit 4096 "$IMAGE"`,
	// A memory cap without the slice and the pids limit.
	`podman run -d --pids-limit 4096 --memory 8g --memory-reservation 6g "$IMAGE"`,
	// The set unquoted, or only its first word, is not the set.
	`podman run -d ${CCY_LIMIT_ARGS[@]} "$IMAGE"`,
	`podman run -d "$CCY_LIMIT_ARGS" "$IMAGE"`,
	// A prefix that wraps, or whose value holds a substitution.
	`CLAUDE_CODE_OAUTH_TOKEN="$T" GH_TOKEN="$G" \
    ccy_agent_container run $DOCKER_FLAGS --rm "$IMAGE_NAME"`,
	`A="$(cat "$f")" podman run x`,
	`A=$(cat f) podman run x`,
	// The engine word starting a continued line, after another word, or inside a command string.
	`nohup \
    podman run -d "$IMAGE"`,
	`timeout 60 env A=1 podman run x`,
	`bash -c "cd /w && podman run x"`,
}

func TestARunIsJudged(t *testing.T) {
	for want, cases := range map[bool][]string{false: passing, true: failing} {
		for _, text := range cases {
			got, err := judge(text)
			if err != nil {
				t.Errorf("%q: %v", text, err)
				continue
			}
			if (len(got) > 0) != want {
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

func TestEveryRunInTheRepositoryPassesTheSet(t *testing.T) {
	root := reporoot.Dir(t)
	listed, err := bashlimits.OSGit{}.Run(context.Background(), root,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		t.Fatal(err)
	}
	launcherRuns := 0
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
		if file == launcher {
			launcherRuns = len(onLine.FindAllString(text, -1))
		}
		found, err := judge(text)
		if err != nil {
			t.Errorf("%s: %v", file, err)
		}
		for _, number := range found {
			t.Errorf("%s:%d: an engine run or create must pass %s", file, number, set)
		}
	}
	if launcherRuns == 0 {
		t.Fatal("found no engine run in the launcher, so this test proves nothing")
	}
}
