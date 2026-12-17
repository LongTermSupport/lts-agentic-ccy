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

The error is judged from the call to the variable's next assignment: any use other than a
comparison with nil clears it (returned, wrapped, passed to errors.Is, os.IsNotExist or any
function, stored, or the function's named result). Test files are not judged. A discarded error
(the blank identifier) is the business of the error-hiding linters, not this rule.

How to fix: return the error with the path, and test absence with errors.Is(err, fs.ErrNotExist):
an exists(path) (bool, error) helper (internal/ccc/folder.go) does it.`,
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
				judgeStatAssign(pass, as, enclosingFunc(stack))
			}
			return true
		})
	}
}

// funcScope is the function a statement is in: its type and its body.
type funcScope struct {
	typ  *ast.FuncType
	body *ast.BlockStmt
}

// enclosingFunc is the nearest function declaration or literal on the stack.
func enclosingFunc(stack []ast.Node) funcScope {
	for i := len(stack) - 1; i >= 0; i-- {
		switch fn := stack[i].(type) {
		case *ast.FuncDecl:
			return funcScope{typ: fn.Type, body: fn.Body}
		case *ast.FuncLit:
			return funcScope{typ: fn.Type, body: fn.Body}
		}
	}
	return funcScope{}
}

// judgeStatAssign reports `_, err := stat(p)` when err is afterwards only compared with nil.
func judgeStatAssign(pass *analysis.Pass, as *ast.AssignStmt, scope funcScope) {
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
	if obj == nil || namedResult(pass, scope.typ, obj) {
		return
	}
	if !errorIsUsed(pass, scope.body, obj, as.End()) {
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

// namedResult is whether obj is one of the function's named results, which a bare return hands on.
func namedResult(pass *analysis.Pass, typ *ast.FuncType, obj types.Object) bool {
	if typ == nil || typ.Results == nil {
		return false
	}
	for _, field := range typ.Results.List {
		for _, name := range field.Names {
			if pass.TypesInfo.Defs[name] == obj {
				return true
			}
		}
	}
	return false
}

// errorIsUsed is whether obj, from after is to its next assignment, is used in any way but a
// comparison with nil.
func errorIsUsed(pass *analysis.Pass, body *ast.BlockStmt, obj types.Object, after token.Pos) bool {
	end := body.End()
	targets := map[*ast.Ident]bool{}
	nilCompared := map[*ast.Ident]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				id, ok := lhs.(*ast.Ident)
				if ok && usesObj(pass, id, obj) {
					targets[id] = true
					if x.Pos() > after && x.End() < end {
						end = x.End()
					}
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
