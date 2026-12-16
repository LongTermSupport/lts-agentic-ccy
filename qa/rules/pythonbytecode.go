package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// pythonNoBytecode are the arguments that leave no bytecode under the tree: -B, and -c, which runs
// text and no file of the tree.
var pythonNoBytecode = []string{"-B", "-c"}

// PythonBytecode keeps a test from running a Python file of the source tree without -B.
var PythonBytecode = &analysis.Analyzer{
	Name: "project_python_bytecode",
	Doc: `project_python_bytecode forbids a test that runs a Python file without -B.

Python writes a __pycache__ beside the module it runs or imports. A Go test that runs a shipped
Python file from the source tree leaves one under files/, and the release tarball packs files/
whole, so TestTheReleaseShipsNoBytecode fails on every local run after the first (issue 199;
it passes on a fresh checkout only because its file sorts before the tests that run the Python).

Flagged, in test files: a call to os/exec.Command or CommandContext, or a runner Cmd literal,
whose program is the constant "python", "python3" or "python3.N" and whose arguments hold no
constant "-B" or "-c" anywhere in their expressions, so append([]string{"-B"}, argv...) counts.
-c runs text, not a file of the tree, so it writes no bytecode there.

Not caught: a program or an argument list held in a variable, a Python started by a shell
script a test writes (those say -B in their text), and a "-B" that is not in the argument list
it is meant for.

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
	if !ok || !isPython(name) {
		return
	}
	for _, arg := range args {
		if arg != nil && holdsConst(pass, arg, pythonNoBytecode) {
			return
		}
	}
	pass.Reportf(node.Pos(), "%s without -B writes a __pycache__ under the source tree, which the release packs (issue 199); pass -B, or build the command in a helper that does", name)
}

// isPython is whether program names a Python interpreter: python, python3 or python3.N.
func isPython(program string) bool {
	return program == "python" || program == "python3" || strings.HasPrefix(program, "python3.")
}

// holdsConst is whether any expression inside expr is a string constant equal to one of wanted.
func holdsConst(pass *analysis.Pass, expr ast.Expr, wanted []string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && !found {
			if s, isConst := constString(pass, e); isConst {
				for _, w := range wanted {
					found = found || s == w
				}
			}
		}
		return !found
	})
	return found
}
