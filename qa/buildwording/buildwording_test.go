// Package buildwording holds the launcher's build announcements to what set-going recognises:
// the line printed before every image build, and every line a launch prints while it waits for
// another's, are written to one file that internal/screen's test reads (lts-agentic-ccy#224).
package buildwording

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const (
	launcherDir = "files/var/local/claude-yolo"
	linesFile   = "internal/screen/testdata/build-announcements.txt"
	waitReport  = "ccy_image_build_waiting"
)

// verb matches a printf verb, which a pane shows as a value: every one is read as 1.
var verb = regexp.MustCompile(`%[0-9]*[sd]`)

// found is what one script holds: the announcement before each build, the wait report's lines,
// and how many wait reports it defines.
type found struct {
	announced []string
	waiting   []string
	reports   int
}

// isBuild says whether these words run an image build, or write one into a command: a container
// command with build or bud anywhere after it, whatever flags stand between. Only these four
// command words are seen: a build run through a variable or another builder is not.
func isBuild(words []*syntax.Word) bool {
	command := false
	for _, word := range words {
		switch word.Lit() {
		case "container_cmd", "podman", "docker", "buildah":
			command = true
		case "build", "bud":
			if command {
				return true
			}
		}
	}
	return false
}

// buildsHere says whether a statement builds an image itself, not through a statement list
// nested in it, which is read as its own list.
func buildsHere(statement *syntax.Stmt) bool {
	builds := false
	syntax.Walk(statement, func(n syntax.Node) bool {
		switch node := n.(type) {
		case *syntax.Block, *syntax.Subshell, *syntax.IfClause, *syntax.WhileClause, *syntax.ForClause,
			*syntax.CaseClause, *syntax.FuncDecl:
			return false
		case *syntax.CallExpr:
			builds = builds || isBuild(node.Args)
		case *syntax.ArrayExpr:
			var words []*syntax.Word
			for _, element := range node.Elems {
				words = append(words, element.Value)
			}
			builds = builds || isBuild(words)
		}
		return true
	})
	return builds
}

// printed is the text of a word as a pane shows it, an expansion read as 1.
func printed(parts []syntax.WordPart) (string, error) {
	var text strings.Builder
	for _, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			text.WriteString(p.Value)
		case *syntax.SglQuoted:
			text.WriteString(p.Value)
		case *syntax.DblQuoted:
			inner, err := printed(p.Parts)
			if err != nil {
				return "", err
			}
			text.WriteString(inner)
		case *syntax.ParamExp:
			text.WriteString("1")
		default:
			return "", fmt.Errorf("%T cannot be read as the text of a line", part)
		}
	}
	return text.String(), nil
}

// lineOf is the line a statement prints: an echo of words, or a printf of one literal format.
func lineOf(statement *syntax.Stmt) (string, error) {
	call, ok := statement.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) < 2 {
		return "", errors.New("it is not an echo or a printf of a line")
	}
	switch call.Args[0].Lit() {
	case "echo":
		var words []string
		for _, word := range call.Args[1:] {
			text, err := printed(word.Parts)
			if err != nil {
				return "", err
			}
			words = append(words, text)
		}
		return strings.Join(words, " "), nil
	case "printf":
		format, err := printed(call.Args[1].Parts)
		if err != nil {
			return "", err
		}
		return verb.ReplaceAllString(strings.TrimSuffix(format, `\n`), "1"), nil
	}
	return "", errors.New("it is not an echo or a printf of a line")
}

// read finds the announcements and the wait report of one script.
func read(name, text string) (found, error) {
	parsed, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), name)
	if err != nil {
		return found{}, err
	}
	var result found
	var bad []error
	lists := func(statements []*syntax.Stmt) {
		for i, statement := range statements {
			if !buildsHere(statement) {
				continue
			}
			at := fmt.Sprintf("%s:%d", name, statement.Pos().Line())
			if i == 0 {
				bad = append(bad, fmt.Errorf("%s: an image build with no line printed before it", at))
				continue
			}
			line, lineErr := lineOf(statements[i-1])
			if lineErr != nil {
				bad = append(bad, fmt.Errorf("%s: the statement before this image build: %w", at, lineErr))
				continue
			}
			result.announced = append(result.announced, line)
		}
	}
	syntax.Walk(parsed, func(n syntax.Node) bool {
		switch node := n.(type) {
		case *syntax.File:
			lists(node.Stmts)
		case *syntax.Block:
			lists(node.Stmts)
		case *syntax.Subshell:
			lists(node.Stmts)
		case *syntax.IfClause:
			lists(node.Cond)
			lists(node.Then)
		case *syntax.WhileClause:
			lists(node.Cond)
			lists(node.Do)
		case *syntax.ForClause:
			lists(node.Do)
		case *syntax.CaseItem:
			lists(node.Stmts)
		case *syntax.CmdSubst:
			lists(node.Stmts)
		case *syntax.FuncDecl:
			if node.Name.Value == waitReport {
				result.reports++
				lines, lineErr := printsOf(name, node.Body)
				result.waiting = append(result.waiting, lines...)
				bad = append(bad, lineErr)
			}
		}
		return true
	})
	return result, errors.Join(bad...)
}

// printsOf is the line of every echo and printf in a function.
func printsOf(name string, body *syntax.Stmt) ([]string, error) {
	var lines []string
	var bad []error
	syntax.Walk(body, func(n syntax.Node) bool {
		statement, ok := n.(*syntax.Stmt)
		if !ok {
			return true
		}
		call, ok := statement.Cmd.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 || (call.Args[0].Lit() != "echo" && call.Args[0].Lit() != "printf") {
			return true
		}
		line, err := lineOf(statement)
		if err != nil {
			bad = append(bad, fmt.Errorf("%s:%d: %w", name, statement.Pos().Line(), err))
			return true
		}
		lines = append(lines, line)
		return true
	})
	return lines, errors.Join(bad...)
}

// scripts is every bash script of the launcher.
func scripts(root string) (map[string]string, error) {
	texts := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, launcherDir), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return err
		}
		first, _, _ := strings.Cut(string(content), "\n")
		if strings.HasSuffix(path, ".bash") || (strings.HasPrefix(first, "#!") && strings.HasSuffix(first, "bash")) {
			texts[path] = string(content)
		}
		return nil
	})
	return texts, err
}

func TestEveryBuildAnnouncementIsTheOneSetGoingReads(t *testing.T) {
	root := reporoot.Dir(t)
	texts, err := scripts(root)
	if err != nil {
		t.Fatal(err)
	}
	var all found
	for name, text := range texts {
		one, readErr := read(name, text)
		if readErr != nil {
			t.Error(readErr)
		}
		all.announced = append(all.announced, one.announced...)
		all.waiting = append(all.waiting, one.waiting...)
		all.reports += one.reports
	}
	if len(all.announced) == 0 || all.reports != 1 || len(all.waiting) == 0 {
		t.Fatalf("found %d image builds and %d wait reports with %d lines: the launcher was not read", len(all.announced), all.reports, len(all.waiting))
	}

	lines := slices.Concat(all.announced, all.waiting)
	slices.Sort(lines)
	want := strings.Join(slices.Compact(lines), "\n") + "\n"

	got, err := os.ReadFile(filepath.Join(root, linesFile))
	if err != nil {
		t.Fatalf("%v\n%s must hold:\n%s", err, linesFile, want)
	}
	if string(got) != want {
		t.Fatalf("%s is not what the launcher prints; it must hold:\n%s", linesFile, want)
	}
}

func TestEachWayAnAnnouncementGoesMissingIsReported(t *testing.T) {
	cases := map[string]string{
		"a build with nothing before it":  "f() {\n  podman build .\n}\n",
		"a build with a flag in front":    "f() {\n  podman --remote build .\n}\n",
		"a build with a flag and value":   "f() {\n  container_cmd --log-level debug build .\n}\n",
		"a build under another word":      "f() {\n  podman image build .\n}\n",
		"a build after another command":   "f() {\n  echo hello\n  set -e\n  container_cmd build .\n}\n",
		"an array after another command":  "f() {\n  x=1\n  build=(container_cmd build .)\n}\n",
		"a line it cannot read":           "f() {\n  echo \"$(date)\"\n  container_cmd build .\n}\n",
		"a wait line it cannot read":      waitReport + "() {\n  printf \"$(date)\"\n}\n",
		"an announcement in another list": "echo building\nif true; then\n  docker build .\nfi\n",
	}
	for name, script := range cases {
		if _, err := read(name, script); err == nil {
			t.Errorf("%s: %q was not reported", name, script)
		}
	}
}
