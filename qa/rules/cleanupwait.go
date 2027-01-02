package rules

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// CleanupWaitContext keeps a test's cleanup from waiting on a command the test's context bounds.
var CleanupWaitContext = &analysis.Analyzer{
	Name: "project_cleanup_wait_context",
	Doc: `project_cleanup_wait_context flags, in a _test.go file, a Wait inside a t.Cleanup function on a
command made with exec.CommandContext from the test's own context, or one derived from it. The
testing package cancels that context before the cleanups run: the command is killed then, and
Wait answers with the cancellation when the process had already ended, so the test fails or not by
timing (issue 386). A struct field counts as bound when any value the package gives it is.

Not caught: a wait reached through a function the cleanup calls, or a method value given to
Cleanup; a command or context handed in as a parameter, returned by a function, or put in a
struct by position.

How to fix: make the command with context.WithoutCancel(t.Context()) and have the cleanup end the
process itself before it waits.`,
	Run:        perPass(runCleanupWaitContext),
	ResultType: noResultType,
}

// derivingContext are the functions whose context ends with their first argument's.
var derivingContext = []string{
	"context.WithCancel", "context.WithCancelCause", "context.WithTimeout", "context.WithTimeoutCause",
	"context.WithDeadline", "context.WithDeadlineCause", "context.WithValue",
}

func runCleanupWaitContext(pass *analysis.Pass) {
	values := assignedValues(pass)
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if ok && isCleanup(pass, call) {
				reportBoundWaits(pass, values, call.Args[0])
			}
			return true
		})
	}
}

// isCleanup is whether the call registers a test's cleanup.
func isCleanup(pass *analysis.Pass, call *ast.CallExpr) bool {
	return len(call.Args) == 1 && isTestingMethod(calledFunc(pass, call), "Cleanup")
}

// isTestingMethod is whether f is the method name of the testing package.
func isTestingMethod(f *types.Func, name string) bool {
	return f != nil && f.Pkg() != nil && f.Pkg().Path() == "testing" && f.Name() == name
}

// reportBoundWaits reports each Wait in the cleanup on a command the test's context bounds.
func reportBoundWaits(pass *analysis.Pass, values map[types.Object][]ast.Expr, cleanup ast.Expr) {
	ast.Inspect(cleanup, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && isCallOf(pass, call, "(*os/exec.Cmd).Wait") && boundToTest(pass, values, receiverOf(call), map[types.Object]bool{}) {
			pass.Reportf(call.Pos(), "cleanup waits on a command bound to the test's context, which is canceled before cleanups run")
		}
		return true
	})
}

// boundToTest is whether the command or context e names ends with the test's context.
func boundToTest(pass *analysis.Pass, values map[types.Object][]ast.Expr, e ast.Expr, seen map[types.Object]bool) bool {
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	case *ast.CallExpr:
		f := calledFunc(pass, x)
		switch {
		case isTestingMethod(f, "Context"):
			return true
		case f == nil || len(x.Args) == 0:
			return false
		case f.FullName() == "os/exec.CommandContext" || slices.Contains(derivingContext, f.FullName()):
			return boundToTest(pass, values, x.Args[0], seen)
		}
		return false
	default:
		return false
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil || seen[obj] {
		return false
	}
	seen[obj] = true
	return slices.ContainsFunc(values[obj], func(value ast.Expr) bool {
		return boundToTest(pass, values, value, seen)
	})
}

// assignedValues is every expression the package assigns to each variable and field. Of a call
// answering several values, the first variable takes the call.
func assignedValues(pass *analysis.Pass) map[types.Object][]ast.Expr {
	values := map[types.Object][]ast.Expr{}
	assign := func(to, value ast.Expr) {
		var id *ast.Ident
		switch x := to.(type) {
		case *ast.Ident:
			id = x
		case *ast.SelectorExpr:
			id = x.Sel
		default:
			return
		}
		if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
			values[obj] = append(values[obj], value)
		}
	}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				for i, value := range node.Rhs {
					assign(node.Lhs[i], value)
				}
			case *ast.ValueSpec:
				for i, value := range node.Values {
					assign(node.Names[i], value)
				}
			case *ast.KeyValueExpr:
				assign(node.Key, node.Value)
			}
			return true
		})
	}
	return values
}
