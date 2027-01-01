package hostconfig

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"
)

var wrappers = []string{
	"command", "builtin", "exec", "time", "env", "nice", "timeout", "nohup", "sudo", "xargs",
	"stdbuf", "setsid", "flock", "runuser",
}

// spelled is a word with its quoting removed, each variable written as "$name" and every other
// expansion as "$".
func spelled(parts []syntax.WordPart) string {
	var text strings.Builder
	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			joined := strings.ReplaceAll(part.Value, "\\\n", "")
			text.WriteString(strings.ReplaceAll(joined, `\`, ""))
		case *syntax.SglQuoted:
			text.WriteString(part.Value)
		case *syntax.DblQuoted:
			text.WriteString(spelled(part.Parts))
		case *syntax.ParamExp:
			text.WriteString("$" + part.Param.Value)
		default:
			text.WriteString("$")
		}
	}
	return text.String()
}

func wordsOf(call *syntax.CallExpr) []string {
	words := make([]string, len(call.Args))
	for i, word := range call.Args {
		words[i] = spelled(word.Parts)
	}
	return words
}

// commandsAt is where a command's words may name the program that runs: first, or anywhere behind
// a wrapper word. `command -v` runs nothing.
func commandsAt(words []string) []int {
	if len(words) == 0 {
		return nil
	}
	first := path.Base(words[0])
	if !slices.Contains(wrappers, first) {
		return []int{0}
	}
	at := []int{0}
	for i := 1; i < len(words); i++ {
		if path.Base(words[i-1]) == "command" && (words[i] == "-v" || words[i] == "-V") {
			return nil
		}
		at = append(at, i)
	}
	return at
}

// runsAt is where a command's words run one of the programs, -1 for nowhere. A variable whose
// name holds "git" stands for git.
func runsAt(words []string, programs ...string) int {
	for _, at := range commandsAt(words) {
		word := words[at]
		if slices.Contains(programs, path.Base(word)) {
			return at
		}
		if slices.Contains(programs, "git") && strings.HasPrefix(word, "$") &&
			strings.Contains(strings.ToLower(word), "git") {
			return at
		}
	}
	return -1
}

// names is where any word of a command is one of the programs: a shell is handed its text behind
// commands that are no wrapper, such as a container's exec.
func names(words []string, programs ...string) int {
	return slices.IndexFunc(words, func(word string) bool { return slices.Contains(programs, path.Base(word)) })
}

// handedOn is the text a command gives a shell to run as its own words: eval's, trap's action and
// the argument of a shell's -c.
func handedOn(words []string) (string, bool) {
	at := runsAt(words, "eval", "trap")
	if at < 0 {
		at = names(words, "bash", "sh", "su", "flock")
	}
	if at < 0 {
		return "", false
	}
	program, args := path.Base(words[at]), words[at+1:]
	commandString := false
	for i := 0; i < len(args); i++ {
		word := args[i]
		switch {
		case word == "--":
		case program == "eval":
			return strings.Join(args[i:], " "), true
		case program == "trap":
			return word, !strings.HasPrefix(word, "-")
		case strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--"):
			commandString = commandString || strings.Contains(word, "c")
			if strings.HasSuffix(word, "o") {
				i++
			}
		case strings.HasPrefix(word, "-"):
		case commandString:
			return word, true
		}
	}
	return "", false
}

// readsAShell says whether a command takes its input as a script.
func readsAShell(words []string) bool { return names(words, "bash", "sh", "ssh") >= 0 }

// heredocs is the text of the heredocs and here-strings of a statement.
func heredocs(stmt *syntax.Stmt) []string {
	var texts []string
	for _, redirect := range stmt.Redirs {
		switch redirect.Op {
		case syntax.Hdoc, syntax.DashHdoc:
			if redirect.Hdoc != nil {
				texts = append(texts, spelled(redirect.Hdoc.Parts))
			}
		case syntax.WordHdoc:
			texts = append(texts, spelled(redirect.Word.Parts))
		}
	}
	return texts
}

// shellText is the text a node hands to a shell.
func shellText(node syntax.Node) []string {
	switch node := node.(type) {
	case *syntax.CallExpr:
		if text, ok := handedOn(wordsOf(node)); ok {
			return []string{text}
		}
	case *syntax.Stmt:
		if call, ok := node.Cmd.(*syntax.CallExpr); ok && readsAShell(wordsOf(call)) {
			return heredocs(node)
		}
	case *syntax.BinaryCmd:
		if node.Op != syntax.Pipe && node.Op != syntax.PipeAll {
			return nil
		}
		if call, ok := node.Y.Cmd.(*syntax.CallExpr); !ok || !readsAShell(wordsOf(call)) {
			return nil
		}
		var texts []string
		syntax.Walk(node.X, func(inner syntax.Node) bool {
			if stmt, ok := inner.(*syntax.Stmt); ok {
				texts = append(texts, heredocs(stmt)...)
			}
			return true
		})
		return texts
	}
	return nil
}

// scope is one function body, or the code outside every function.
type scope struct{ pinned bool }

// walkShell calls visit with every node of a script in source order, and of the text the script
// hands to a shell, to any depth. line is the script's own line, for shell text the line that
// holds it.
func walkShell(t *testing.T, name, text string, visit func(node syntax.Node, line uint, in *scope)) {
	t.Helper()
	var parse func(name, text string, outer uint, in *scope)
	parse = func(name, text string, outer uint, in *scope) {
		file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var walk func(root syntax.Node, in *scope)
		walk = func(root syntax.Node, in *scope) {
			syntax.Walk(root, func(node syntax.Node) bool {
				if node == nil {
					return true
				}
				if function, ok := node.(*syntax.FuncDecl); ok {
					walk(function.Body, &scope{})
					return false
				}
				line := outer
				if line == 0 {
					line = node.Pos().Line()
				}
				visit(node, line, in)
				for _, inner := range shellText(node) {
					parse(fmt.Sprintf("%s:%d", name, line), inner, line, in)
				}
				return true
			})
		}
		walk(file, in)
	}
	parse(name, text, 0, &scope{})
}
