package rules

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// pythonProgram is an interpreter by name or path: python, python3 or python3.N.
var pythonProgram = regexp.MustCompile(`^(.*/)?python(3(\.[0-9]+)?)?$`)

// pythonShortFlags is a short-flag cluster of the interpreter: -I, -IB, -Ic.
var pythonShortFlags = regexp.MustCompile(`^-[A-Za-z]+$`)

// pythonValueFlags are the interpreter flags that take the next argument as their value.
var pythonValueFlags = map[string]bool{"-W": true, "-X": true}

// PythonBytecode keeps a test from running a Python file of the source tree without -B.
var PythonBytecode = &analysis.Analyzer{
	Name: "project_python_bytecode",
	Doc: `project_python_bytecode forbids a test that runs a Python file without -B.

Python writes a __pycache__ beside the module it runs or imports. A Go test that runs a shipped
Python file from the source tree leaves one under files/, and the release tarball packs files/
whole, so TestTheReleaseShipsNoBytecode fails on every local run after the first (issue 199;
it passes on a fresh checkout only because its file sorts before the tests that run the Python).

Flagged, in test files: a call to os/exec.Command or CommandContext, or a runner Cmd literal,
whose program is the constant "python", "python3" or "python3.N" (a path to one counts) and whose
interpreter flags carry neither -B nor -c. The arguments are read in order, as the interpreter
reads them, through a []string literal and append: a flag cluster (-IB, -Ic) counts for the
letters in it, -W and -X skip their value, and the first argument that is not a flag (the script
or the module after -m) ends the interpreter's flags, so a -c or -B after it is the script's and
clears nothing. An argument that is not a constant (a variable, a spread slice) ends them too.
-c runs text, not a file of the tree, so it writes no bytecode there.

Not caught: a program held in a variable, a call through a dot-import, PYTHONDONTWRITEBYTECODE
set in the child's environment instead of -B (the rule asks for -B at the call), and a Python
started by a shell script a test writes (those say -B in their text).

How to fix: put -B before the script ("python3", "-B", "-I", script), or build the command in
one test helper that does.`,
	Run:        perPass(runPythonBytecode),
	ResultType: noResultType,
}

func runPythonBytecode(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if !strings.HasSuffix(pass.Fset.Position(f.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if name, args, ok := execCall(pass, n); ok {
					checkPython(pass, n, name, args)
				}
			case *ast.CompositeLit:
				if tv, ok := pass.TypesInfo.Types[n]; ok && isCmdType(tv.Type) {
					if name, args := cmdNameArgs(n); name != nil {
						checkPython(pass, n, name, []ast.Expr{args})
					}
				}
			}
			return true
		})
	}
}

// execCall is the program and the arguments of a call to os/exec.Command or CommandContext.
func execCall(pass *analysis.Pass, call *ast.CallExpr) (ast.Expr, []ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, nil, false
	}
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
		return nil, nil, false
	}
	switch fn.Name() {
	case "Command":
		if len(call.Args) > 0 {
			return call.Args[0], call.Args[1:], true
		}
	case "CommandContext":
		if len(call.Args) > 1 {
			return call.Args[1], call.Args[2:], true
		}
	}
	return nil, nil, false
}

// checkPython reports node when program is a Python and none of args carries a flag that keeps
// bytecode out of the tree.
func checkPython(pass *analysis.Pass, node ast.Node, program ast.Expr, args []ast.Expr) {
	name, ok := constString(pass, program)
	if !ok || !pythonProgram.MatchString(name) {
		return
	}
	var elems []ast.Expr
	for _, arg := range args {
		elems = append(elems, flatten(pass, arg)...)
	}
	if keepsBytecodeOut(pass, elems) {
		return
	}
	pass.Reportf(node.Pos(), "%s without -B writes a __pycache__ under the source tree, which the release packs (issue 199); pass -B, or build the command in a helper that does", name)
}

// flatten is the elements of expr in order: a []string literal's elements and an append's
// arguments, each flattened in turn; any other expression is one element.
func flatten(pass *analysis.Pass, expr ast.Expr) []ast.Expr {
	switch e := ast.Unparen(expr).(type) {
	case nil:
		return nil
	case *ast.CompositeLit:
		var out []ast.Expr
		for _, elt := range e.Elts {
			out = append(out, flatten(pass, elt)...)
		}
		return out
	case *ast.CallExpr:
		if isAppend(pass, e) {
			var out []ast.Expr
			for _, arg := range e.Args {
				out = append(out, flatten(pass, arg)...)
			}
			return out
		}
	}
	return []ast.Expr{expr}
}

// keepsBytecodeOut reads the interpreter's flags in order and is whether -B or -c, alone or in a
// cluster, is among them. The first argument that is not a flag, or is not a constant, ends them.
func keepsBytecodeOut(pass *analysis.Pass, elems []ast.Expr) bool {
	skip := false
	for _, e := range elems {
		if skip {
			skip = false
			continue
		}
		s, isConst := constString(pass, e)
		switch {
		case !isConst:
			return false
		case s == "-B" || s == "-c":
			return true
		case pythonValueFlags[s]:
			skip = true
		case pythonShortFlags.MatchString(s):
			if strings.ContainsAny(s[1:], "Bc") {
				return true
			}
		case strings.HasPrefix(s, "--"):
		default:
			return false
		}
	}
	return false
}
