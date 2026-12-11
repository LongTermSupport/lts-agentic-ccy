package rules

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// skipMethods are the testing methods that end a test without a verdict.
var skipMethods = []string{"Skip", "Skipf", "SkipNow"}

// ToolMissingSkip keeps a test from skipping because a program it needs is not installed.
var ToolMissingSkip = &analysis.Analyzer{
	Name: "project_tool_missing_skip",
	Doc: `project_tool_missing_skip forbids a test that skips when a program is not installed.

A test that calls t.Skip when exec.LookPath cannot find a program passes on a host without it, so
a runner that lacks the program is green without the real program ever having run. tmuxccy's
three real-tmux tests and ccyguards' jq comparison did this: the gate named them passing and
none of them ran. The program the test needs is a requirement of the host that runs the gate, and
a missing one is a red test, with the install named.

Flagged, in test files: a call to Skip, Skipf or SkipNow on a testing.T, B or F inside an if
whose init statement or condition calls os/exec.LookPath, in either branch. A skip for another
reason (root, a terminal, an environment variable) is not flagged, and neither is a LookPath
whose failure fails the test or only picks a path.

Not caught: a LookPath answer kept in a variable and judged by a later statement, a program
found through another call (a helper that wraps LookPath, exec.Command's Start error) and a
skip reached through a function the test calls.

How to fix: t.Fatalf the missing program ("tmux is required: install it"), and make the CI
runner install it (apt-packages in .github/workflows/ci.yml).`,
	Run:        perPass(runToolMissingSkip),
	ResultType: noResultType,
}

func runToolMissingSkip(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}

		seen := map[token.Pos]bool{}

		ast.Inspect(f, func(n ast.Node) bool {
			stmt, ok := n.(*ast.IfStmt)
			if !ok || !looksUpProgram(pass, stmt) {
				return true
			}

			for _, branch := range []ast.Node{stmt.Body, stmt.Else} {
				if branch == nil {
					continue
				}

				reportSkips(pass, branch, seen)
			}

			return true
		})
	}
}

// looksUpProgram is whether the if's init statement or condition calls exec.LookPath.
func looksUpProgram(pass *analysis.Pass, stmt *ast.IfStmt) bool {
	found := false

	for _, part := range []ast.Node{stmt.Init, stmt.Cond} {
		if part == nil {
			continue
		}

		ast.Inspect(part, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			if fn := calledFunc(pass, call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "os/exec" && fn.Name() == "LookPath" {
				found = true
			}

			return true
		})
	}

	return found
}

// reportSkips flags each testing skip under the branch once.
func reportSkips(pass *analysis.Pass, branch ast.Node, seen map[token.Pos]bool) {
	ast.Inspect(branch, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || seen[call.Pos()] {
			return true
		}

		fn := calledFunc(pass, call)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || !isOneOf(fn.Name(), skipMethods) {
			return true
		}

		seen[call.Pos()] = true

		pass.Reportf(call.Pos(), "%s skips when a program is not installed, so a host without it passes untested: fail the test and have the runner install the program", fn.Name())

		return true
	})
}

func isOneOf(name string, names []string) bool {
	for _, candidate := range names {
		if name == candidate {
			return true
		}
	}

	return false
}
