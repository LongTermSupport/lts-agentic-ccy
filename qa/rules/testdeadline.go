package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// boundPackage holds the bounds a test waits under, one copy in each module.
const boundPackage = "internal/testbound"

// boundNames are the bounds of boundPackage.
var boundNames = []string{"Wait", "Build"}

// deadlineArgs is, for each function that sets a deadline, the position of its duration.
var deadlineArgs = map[string]int{
	"context.WithTimeout":      1,
	"context.WithTimeoutCause": 1,
	"time.After":               0,
	"time.AfterFunc":           0,
	"time.NewTimer":            0,
	"(*time.Timer).Reset":      0,
}

// TestDeadline keeps the deadlines a test file sets through the standard library at the one
// named bound.
var TestDeadline = &analysis.Analyzer{
	Name: "project_test_deadline",
	Doc: `project_test_deadline flags a deadline a _test.go file writes itself: a constant positive
duration given to context.WithTimeout or WithTimeoutCause, time.After, AfterFunc or NewTimer,
Timer.Reset, or set as exec.Cmd.WaitDelay. A bound of a few seconds that a quiet host never
reaches fails a test on a loaded one, and the failure reads as a defect of the code.

A Time.Add is a deadline by its use: added to time.Now(), given to context.WithDeadline or a
Set...Deadline method, or compared with time.Now(). Other arithmetic on times is a test's own
simulated clock or data, which nothing waits on, and is not flagged. time.Now().Add is flagged
even where the time is only data: data comes from a fixed time, so that a test does not turn on
when it runs.

A loop over a constant count whose own statements call time.Sleep is a deadline written as a
count, and is flagged: loop while testbound.Polling() holds instead (a test of the QA module adds
Polling to qa/internal/testbound first). A repeat of an action is not a poll: it loops over its
cases or on a condition of its own, not on a count with a pause.

Not caught: a duration held in a variable or computed at run time; a time built from a variable
and used as a deadline elsewhere; a loop that bounds itself with time.Since or time.Until; an
assertion library's Eventually and Never; a Timeout field (http.Client, net.Dialer) and
net.DialTimeout; a helper of this project that takes a duration; a deadline in a file that is
not a _test.go file; a counted loop that pauses another way or inside a nested statement, or that
counts downwards; and time.Sleep outside such a loop, which is a pause and no deadline.

How to fix: use testbound.Wait, or testbound.Build for a wait on a build (internal/testbound, or
qa/internal/testbound in the QA module);
a time that is only data comes from a fixed time. A test that waits for something NOT to happen
ends on an event instead of a clock.`,
	Run:        perPass(runTestDeadline),
	ResultType: noResultType,
}

func runTestDeadline(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if countedPoll(pass, n) {
				pass.Reportf(n.Pos(), "test deadline: a loop that pauses a counted number of times; poll while testbound.Polling() holds")
			}
			for _, d := range durationsSet(pass, n) {
				if ownDeadline(pass, d) {
					pass.Reportf(d.Pos(), "test deadline written here: a wait takes testbound.Wait, a time that is only data a fixed time")
				}
			}
			return true
		})
	}
}

// countedPoll is whether n is a loop over a constant count whose own statements sleep.
func countedPoll(pass *analysis.Pass, n ast.Node) bool {
	var count ast.Expr
	var body *ast.BlockStmt
	switch loop := n.(type) {
	case *ast.RangeStmt:
		count, body = loop.X, loop.Body
	case *ast.ForStmt:
		count, body = stepsTo(loop), loop.Body
	default:
		return false
	}
	if count == nil {
		return false
	}
	value := pass.TypesInfo.Types[count].Value
	if value == nil || value.Kind() != constant.Int {
		return false
	}
	return slices.ContainsFunc(body.List, func(stmt ast.Stmt) bool {
		expr, ok := stmt.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := expr.X.(*ast.CallExpr)
		return ok && isCallOf(pass, call, "time.Sleep")
	})
}

// stepsTo is the number a loop's own step counts towards, nil where the loop has no step or
// compares nothing with it.
func stepsTo(loop *ast.ForStmt) ast.Expr {
	cond, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || loop.Post == nil || (cond.Op != token.LSS && cond.Op != token.LEQ) {
		return nil
	}
	return cond.Y
}

// durationsSet is each expression the node sets a deadline's duration with.
func durationsSet(pass *analysis.Pass, n ast.Node) []ast.Expr {
	switch node := n.(type) {
	case *ast.CallExpr:
		f := calledFunc(pass, node)
		if f == nil {
			return nil
		}
		if i, ok := deadlineArgs[f.FullName()]; ok && i < len(node.Args) {
			return []ast.Expr{node.Args[i]}
		}
		return heldAgainstClock(pass, f, node)
	case *ast.AssignStmt:
		var set []ast.Expr
		for i, lhs := range node.Lhs {
			if sel, ok := lhs.(*ast.SelectorExpr); ok && i < len(node.Rhs) && isWaitDelay(pass.TypesInfo.Uses[sel.Sel]) {
				set = append(set, node.Rhs[i])
			}
		}
		return set
	case *ast.KeyValueExpr:
		if key, ok := node.Key.(*ast.Ident); ok && isWaitDelay(pass.TypesInfo.Uses[key]) {
			return []ast.Expr{node.Value}
		}
	}
	return nil
}

// heldAgainstClock is the duration of each Time.Add in the call that the real clock is held
// against: added to time.Now(), given as a deadline, or compared with time.Now(). Arithmetic
// put to no such use is a test's own clock, which nothing waits on.
func heldAgainstClock(pass *analysis.Pass, f *types.Func, call *ast.CallExpr) []ast.Expr {
	if f.FullName() == "(time.Time).Add" {
		if isNowCall(pass, receiverOf(call)) {
			return call.Args
		}
		return nil
	}
	if !takesDeadline(pass, f, call) {
		return nil
	}
	var set []ast.Expr
	for _, arg := range call.Args {
		add, ok := ast.Unparen(arg).(*ast.CallExpr)
		// An Add on time.Now() is found at the Add itself.
		if ok && isCallOf(pass, add, "(time.Time).Add") && !isNowCall(pass, receiverOf(add)) {
			set = append(set, add.Args...)
		}
	}
	return set
}

// takesDeadline is whether the call takes a time the real clock is held against.
func takesDeadline(pass *analysis.Pass, f *types.Func, call *ast.CallExpr) bool {
	switch f.FullName() {
	case "context.WithDeadline", "context.WithDeadlineCause":
		return true
	case "(time.Time).Before", "(time.Time).After":
		return isNowCall(pass, receiverOf(call))
	}
	switch f.Name() {
	case "SetDeadline", "SetReadDeadline", "SetWriteDeadline":
		return true
	}
	return false
}

// receiverOf is the expression a method is called on, nil for a call of no selector.
func receiverOf(call *ast.CallExpr) ast.Expr {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	return sel.X
}

// isNowCall is whether e is a call of time.Now.
func isNowCall(pass *analysis.Pass, e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	return ok && isCallOf(pass, call, "time.Now")
}

// isCallOf is whether the call is of the function of that full name.
func isCallOf(pass *analysis.Pass, call *ast.CallExpr, name string) bool {
	f := calledFunc(pass, call)
	return f != nil && f.FullName() == name
}

// isWaitDelay is whether obj is the WaitDelay field of os/exec.Cmd.
func isWaitDelay(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && v.IsField() && v.Name() == "WaitDelay" && v.Pkg() != nil && v.Pkg().Path() == "os/exec"
}

// ownDeadline is whether d is a constant positive duration other than the named bound.
func ownDeadline(pass *analysis.Pass, d ast.Expr) bool {
	value := pass.TypesInfo.Types[d].Value
	if value == nil || constant.Sign(value) <= 0 {
		return false
	}
	var id *ast.Ident
	switch e := ast.Unparen(d).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return true
	}
	obj := pass.TypesInfo.Uses[id]
	return obj == nil || obj.Pkg() == nil || !slices.Contains(boundNames, obj.Name()) || !ownedBy(obj.Pkg().Path(), boundPackage)
}
