package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// StatErrorIsAbsence flags a Stat or Lstat whose error is read only as nil.
var StatErrorIsAbsence = &analysis.Analyzer{
	Name: "project_stat_error_is_absence",
	Doc: `project_stat_error_is_absence flags a call to os.Stat, os.Lstat, fs.Stat or an *os.Root's
Stat or Lstat whose error is assigned to a variable that is afterwards only compared with nil.

Only fs.ErrNotExist (and, for a path through a plain file, ENOTDIR) means a path is absent. A
permission error, a link loop or an I/O error is a failure to look, and code that reads err != nil
as "the file is not there" goes on as if the file were absent and never says it could not look
(issue 212: the CI path chose the stock image for a project whose Dockerfile it could not look at).

The error is judged from the call to the variable's next assignment among the statements beside
it (an assignment in a branch may not run, so it ends nothing): any use other than a comparison
with nil clears it (returned, wrapped, passed to errors.Is, fsx.Absent, os.IsNotExist or any
function, stored, or the function's named result). A closure is judged with the function around
it. Test files are not judged. A discarded error (the blank identifier) is the business of the
error-hiding linters, not this rule.

Not caught: a result bound with var, a Stat held in a variable (stat := os.Stat), a Stat method of
an fs.FS, fs.StatFS or *os.File, and an error read through a helper that itself reads it only as nil.

How to fix: return the error with the path, and test absence with fsx.Absent(err) (not-exist or a
plain file above the path): an exists(path) (bool, error) helper (internal/ccc/folder.go) does it.`,
	Run:        perPass(runStatErrorIsAbsence),
	ResultType: noResultType,
}

const statErrorFix = "this %s's error is read only as nil, so a path it could not look at reads as absent (project_stat_error_is_absence): " +
	"return the error with the path, and test absence with errors.Is(err, fs.ErrNotExist)"

func runStatErrorIsAbsence(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			if as, ok := n.(*ast.AssignStmt); ok {
				judgeStatAssign(pass, as, stack)
			}
			return true
		})
	}
}

// funcScope is the function a statement is in: the outermost declaration's body, which holds
// every closure a variable of it may be used in, and the types of every function around the
// statement, whose named results hand an error on.
type funcScope struct {
	types []*ast.FuncType
	body  *ast.BlockStmt
}

// enclosingFunc is the function declaration on the stack and every function type around the
// statement, closures included.
func enclosingFunc(stack []ast.Node) funcScope {
	var scope funcScope
	for _, n := range stack {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			scope.types = append(scope.types, fn.Type)
			scope.body = fn.Body
		case *ast.FuncLit:
			scope.types = append(scope.types, fn.Type)
		}
	}
	return scope
}

// windowEnd is where the stat's error stops being the one in hand: the next assignment of the
// variable among the statements beside the call (one in a branch may not run, so it ends
// nothing), the end of the statement that scopes it when the call is in its init, else the end
// of the function.
func windowEnd(pass *analysis.Pass, stack []ast.Node, as *ast.AssignStmt, obj types.Object, body *ast.BlockStmt) token.Pos {
	var list []ast.Stmt
	switch parent := stack[len(stack)-2].(type) {
	case *ast.BlockStmt:
		list = parent.List
	case *ast.CaseClause:
		list = parent.Body
	case *ast.CommClause:
		list = parent.Body
	case *ast.IfStmt, *ast.ForStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
		return parent.End()
	}
	for _, stmt := range list {
		next, ok := stmt.(*ast.AssignStmt)
		if !ok || next.Pos() <= as.Pos() {
			continue
		}
		for _, lhs := range next.Lhs {
			if id, isIdent := lhs.(*ast.Ident); isIdent && usesObj(pass, id, obj) {
				return next.End()
			}
		}
	}
	return body.End()
}

// judgeStatAssign reports `_, err := stat(p)` when err is afterwards only compared with nil.
func judgeStatAssign(pass *analysis.Pass, as *ast.AssignStmt, stack []ast.Node) {
	scope := enclosingFunc(stack)
	if scope.body == nil || len(as.Rhs) != 1 || len(as.Lhs) != 2 {
		return
	}
	call, isCall := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	if !isCall {
		return
	}
	name, isStat := statCallName(pass, call)
	if !isStat {
		return
	}
	errID, isIdent := as.Lhs[1].(*ast.Ident)
	if !isIdent || errID.Name == "_" {
		return
	}
	obj := pass.TypesInfo.Defs[errID]
	if obj == nil {
		obj = pass.TypesInfo.Uses[errID]
	}
	if obj == nil || namedResult(pass, scope.types, obj) {
		return
	}
	if !errorIsUsed(pass, scope.body, obj, as.End(), windowEnd(pass, stack, as, obj, scope.body)) {
		pass.Reportf(call.Pos(), statErrorFix, name)
	}
}

// statCallName is the name of a call to a Stat or Lstat that looks at a path, as a report says it.
func statCallName(pass *analysis.Pass, call *ast.CallExpr) (string, bool) {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil || (fn.Name() != "Stat" && fn.Name() != "Lstat") {
		return "", false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return "", false
	}
	if sig.Recv() == nil {
		path := fn.Pkg().Path()
		return fn.Pkg().Name() + "." + fn.Name(), path == "os" || path == "io/fs"
	}
	recv := sig.Recv().Type()
	if ptr, isPtr := recv.(*types.Pointer); isPtr {
		recv = ptr.Elem()
	}
	named, isNamed := recv.(*types.Named)
	if !isNamed || named.Obj().Pkg() == nil {
		return "", false
	}
	return "Root." + fn.Name(), named.Obj().Pkg().Path() == "os" && named.Obj().Name() == "Root"
}

// namedResult is whether obj is a named result of one of the functions, which a bare return hands on.
func namedResult(pass *analysis.Pass, funcTypes []*ast.FuncType, obj types.Object) bool {
	for _, typ := range funcTypes {
		if typ == nil || typ.Results == nil {
			continue
		}
		for _, field := range typ.Results.List {
			for _, name := range field.Names {
				if pass.TypesInfo.Defs[name] == obj {
					return true
				}
			}
		}
	}
	return false
}

// errorIsUsed is whether obj, from after to end, is used in any way but a comparison with nil.
func errorIsUsed(pass *analysis.Pass, body *ast.BlockStmt, obj types.Object, after, end token.Pos) bool {
	targets := map[*ast.Ident]bool{}
	nilCompared := map[*ast.Ident]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				id, ok := lhs.(*ast.Ident)
				if ok && usesObj(pass, id, obj) {
					targets[id] = true
				}
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				markNilCompared(pass, x, nilCompared)
			}
		}
		return true
	})
	used := false
	ast.Inspect(body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if ok && id.Pos() > after && id.End() <= end && usesObj(pass, id, obj) && !targets[id] && !nilCompared[id] {
			used = true
		}
		return !used
	})
	return used
}

// usesObj is whether the identifier names obj, as a definition or a use.
func usesObj(pass *analysis.Pass, id *ast.Ident, obj types.Object) bool {
	return pass.TypesInfo.Uses[id] == obj || pass.TypesInfo.Defs[id] == obj
}

// markNilCompared records the identifier a comparison sets against nil.
func markNilCompared(pass *analysis.Pass, cmp *ast.BinaryExpr, marked map[*ast.Ident]bool) {
	x, xIdent := ast.Unparen(cmp.X).(*ast.Ident)
	y, yIdent := ast.Unparen(cmp.Y).(*ast.Ident)
	switch {
	case xIdent && yIdent && isNilIdent(pass, y):
		marked[x] = true
	case xIdent && yIdent && isNilIdent(pass, x):
		marked[y] = true
	}
}

// isNilIdent is whether the identifier is the predeclared nil.
func isNilIdent(pass *analysis.Pass, id *ast.Ident) bool {
	_, isNil := pass.TypesInfo.Uses[id].(*types.Nil)
	return isNil
}
