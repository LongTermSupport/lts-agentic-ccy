package rules

import (
	"go/ast"
	"go/constant"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// VerdictInChildStatus flags a runner that returns its own verdict as a child's exit status.
var VerdictInChildStatus = &analysis.Analyzer{
	Name: "project_verdict_in_child_status",
	Doc: `project_verdict_in_child_status flags, outside test files, a return of a negative constant
in a result position where the same function also returns a child's status (an expression reading
.Code or .Signal of an ExitError, or calling ExitCode). The negative numbers there are not free: a
signal is carried as its negation, so the runner's "timed out" or "did not start" reads as a signal
and a signal as the verdict (issue 277: the status line reported a command ended by SIGHUP as timed
out).

Not caught: a verdict assigned to a variable, a field or a named result and returned later; a
child's status that comes back from a call in place of a selector. Not judged: the wider class of a
verdict inside the child's own band (a positive 124 or 127 beside its exit code). Any selector
named ExitCode counts as a child's status, whatever its type.

How to fix: give the verdict its own field or result, so the status holds only the child's.`,
	Run:        perPass(runVerdictInChildStatus),
	ResultType: noResultType,
}

func runVerdictInChildStatus(pass *analysis.Pass) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				judgeStatusReturns(pass, fn.Body)
			}
		}
	}
}

// judgeStatusReturns reports the negative constants one function returns where it also returns a
// child's status. A function literal inside it has returns of its own and is judged apart.
func judgeStatusReturns(pass *analysis.Pass, body *ast.BlockStmt) {
	var returns []*ast.ReturnStmt
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncLit:
			judgeStatusReturns(pass, node.Body)
			return false
		case *ast.ReturnStmt:
			returns = append(returns, node)
		}
		return true
	})
	var childAt []int
	for _, r := range returns {
		for i, e := range r.Results {
			if readsChildStatus(pass, e) {
				childAt = append(childAt, i)
			}
		}
	}
	for _, r := range returns {
		for i, e := range r.Results {
			v := pass.TypesInfo.Types[e].Value
			if slices.Contains(childAt, i) && v != nil && v.Kind() == constant.Int && constant.Sign(v) < 0 {
				pass.Reportf(e.Pos(), "project_verdict_in_child_status: a negative constant is returned where a child's "+
					"status is, so it reads as a signal and a signal reads as it; give the verdict its own field")
			}
		}
	}
}

// readsChildStatus is whether e reads the status of a command that ran.
func readsChildStatus(pass *analysis.Pass, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "Code", "Signal":
			t := pass.TypesInfo.TypeOf(sel.X)
			found = found || t != nil && strings.HasSuffix(t.String(), "ExitError")
		case "ExitCode":
			found = true
		}
		return true
	})
	return found
}
