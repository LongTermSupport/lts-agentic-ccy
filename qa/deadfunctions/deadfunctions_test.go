// Package deadfunctions holds every function of the repository's bash to one property: something
// outside tests and documentation reaches it.
package deadfunctions

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

var word = regexp.MustCompile(`[A-Za-z0-9_]+`)

// graph is what the tree defines and what names what: a function reached from a root is live.
type graph struct {
	defined map[string]string
	calls   map[string][]string
	roots   []string
}

func newGraph() *graph {
	return &graph{defined: map[string]string{}, calls: map[string][]string{}}
}

func (g *graph) name(from, text string) {
	found := word.FindAllString(text, -1)
	if from == "" {
		g.roots = append(g.roots, found...)
		return
	}
	g.calls[from] = append(g.calls[from], found...)
}

// bash reads one script: a name inside a function counts only when that function is reached.
func (g *graph) bash(file, text string) error {
	parsed, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), file)
	if err != nil {
		return err
	}
	var walk func(from string, node syntax.Node)
	walk = func(from string, node syntax.Node) {
		syntax.Walk(node, func(n syntax.Node) bool {
			switch found := n.(type) {
			case *syntax.FuncDecl:
				g.defined[found.Name.Value] = file
				walk(found.Name.Value, found.Body)
				return false
			case *syntax.Lit:
				g.name(from, found.Value)
			case *syntax.SglQuoted:
				g.name(from, found.Value)
			}
			return true
		})
	}
	walk("", parsed)
	return nil
}

// program reads the string literals of a Go file, which is how Go calls into a sourced library.
func (g *graph) program(file, text string) error {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, text, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	var bad error
	ast.Inspect(parsed, func(n ast.Node) bool {
		literal, ok := n.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			bad = err
			return false
		}
		g.name("", value)
		return true
	})
	return bad
}

// other reads a unit file, a playbook or the like: every line that is not a comment.
func (g *graph) other(text string) {
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			g.name("", line)
		}
	}
}

func (g *graph) dead() []string {
	live := map[string]bool{}
	queue := slices.Clone(g.roots)
	for len(queue) > 0 {
		next := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if _, ok := g.defined[next]; ok && !live[next] {
			live[next] = true
			queue = append(queue, g.calls[next]...)
		}
	}
	var dead []string
	for name := range g.defined {
		if !live[name] {
			dead = append(dead, name)
		}
	}
	slices.Sort(dead)
	return dead
}

func TestOnlyWhatARootReachesIsLive(t *testing.T) {
	g := newGraph()
	err := g.bash("a.bash", `
used() { helper; }
helper() { :; }
unused() { orphan; }
orphan() { :; }
alone() { alone; }
commented() { :; }
trapped() { :; }
quoted() { :; }
from_go() { :; }
from_unit() { :; }
used # commented
trap trapped EXIT
bash -c 'quoted "$1"' _ x
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.program("a.go", `package a
// orphan is only named in a comment here
var script = "source lib; from_go"`); err != nil {
		t.Fatal(err)
	}
	g.other("# unused\nExecStart=bash -c from_unit")

	want := []string{"alone", "commented", "orphan", "unused"}
	if got := g.dead(); !slices.Equal(got, want) {
		t.Errorf("dead: got %q, want %q", got, want)
	}
}

// ignored is a file whose naming of a function makes nothing run it: documentation, plans, the QA
// module's own fixtures and tests.
func ignored(file string) bool {
	if strings.HasPrefix(file, "qa/") || strings.HasPrefix(file, "CLAUDE/") || strings.HasPrefix(file, ".claude/") {
		return true
	}
	// The files here are inputs that the semgrep rules are tested on, never run.
	if strings.HasPrefix(file, ".semgrep/") {
		return true
	}
	if ext := path.Ext(file); ext == ".md" || ext == ".txt" {
		return true
	}
	if strings.HasSuffix(file, "_test.go") || strings.HasPrefix(path.Base(file), "test-") {
		return true
	}
	return slices.ContainsFunc(strings.Split(path.Dir(file), "/"), func(dir string) bool {
		return dir == "tests" || dir == "testdata"
	})
}

func TestEveryBashFunctionIsReached(t *testing.T) {
	root := reporoot.Dir(t)
	listed, err := bashlimits.OSGit{}.Run(context.Background(), root,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		t.Fatal(err)
	}
	g := newGraph()
	for _, file := range strings.Split(strings.TrimRight(listed, "\x00"), "\x00") {
		if ignored(file) {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		isBash, err := bashlimits.IsCandidate(os.DirFS(root), file)
		if err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case isBash:
			err = g.bash(file, string(text))
		case path.Ext(file) == ".go":
			err = g.program(file, string(text))
		default:
			g.other(string(text))
		}
		if err != nil {
			t.Errorf("%s: cannot be read, so it cannot be judged: %v", file, err)
		}
	}
	if len(g.defined) == 0 {
		t.Fatal("found no bash function, so this test proves nothing")
	}
	for _, name := range g.dead() {
		t.Errorf("%s: %s is reached by nothing outside tests", g.defined[name], name)
	}
}
