package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// The packages the rules name by path suffix, so the fixtures and the real module share the tables.
const (
	rulesPkg         = "qa/rules"
	agentbusPkg      = "internal/agentbus"
	termPkg          = "internal/term"
	teamchatPathsPkg = "internal/teamchat/paths"
)

// execOwners are the only packages that may start a process: every external command goes
// through the runner of one of them so a fake sees it.
var execOwners = []string{"internal/execx", "qa/internal/proc"}

// codeField is the field of a child's exit that carries its code.
const codeField = "Code"

// The runner's Cmd fields the rules read.
const (
	cmdNameField = "Name"
	cmdArgsField = "Args"
)

// allowance excuses one function of one package from a rule. It is data, with the reason,
// never a comment in the code. pkg is a package path suffix, as for an owner.
type allowance struct {
	pkg    string
	fn     string // the enclosing function; "" is a package-level declaration
	reason string
}

// argElem is one element of an argv as far as the source shows it: its constant text, or the
// constant prefix of a concatenation, and whether that is all of it.
type argElem struct {
	text string
	full bool
}

// allowedIn is whether the allowance table excuses the function of this package.
func allowedIn(pass *analysis.Pass, fn string, allow []allowance) bool {
	for _, a := range allow {
		if a.fn == fn && ownedBy(pass.Pkg.Path(), a.pkg) {
			return true
		}
	}
	return false
}

// inTree reports whether a package (or its test variant) is the tree or below it, wherever the
// module puts it.
func inTree(pkgPath, tree string) bool {
	path := pkgPath
	if i := strings.IndexByte(path, ' '); i >= 0 {
		path = path[:i]
	}
	path = strings.TrimSuffix(path, "_test")
	return ownedBy(path, tree) || strings.HasPrefix(path, tree+"/") || strings.Contains(path, "/"+tree+"/")
}

// isFieldOf is whether field is one of the fields of the struct type typeName of its package.
func isFieldOf(field *types.Var, typeName string) bool {
	tn, isTypeName := field.Pkg().Scope().Lookup(typeName).(*types.TypeName)
	if !isTypeName {
		return false
	}
	st, isStruct := tn.Type().Underlying().(*types.Struct)
	if !isStruct {
		return false
	}
	for f := range st.Fields() {
		if f == field {
			return true
		}
	}
	return false
}

// isFromChild is whether fn is term.FromChild, the translation of a child's code.
func isFromChild(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil && fn.Name() == "FromChild" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), termPkg)
}

// isString is whether e is of a string type.
func isString(pass *analysis.Pass, e ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// receiverNamed is the named type a method is declared on, nil for a plain function.
func receiverNamed(f *types.Func) *types.Named {
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return nil
	}
	t := sig.Recv().Type()
	if p, isPtr := t.(*types.Pointer); isPtr {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	return named
}

// stringConst is the constant text of expr when it is a string constant.
func stringConst(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	tv, ok := pass.TypesInfo.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// isCmdType is whether t is the runner's Cmd, matched by owner path so fixtures share it.
func isCmdType(t types.Type) bool {
	if t == nil {
		return false
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "Cmd" && ownedByAny(named.Obj().Pkg().Path(), execOwners)
}

// cmdNameArgs is the Name and Args a Cmd literal sets (nil when unset); an unkeyed literal is
// Name, Args, ...
func cmdNameArgs(lit *ast.CompositeLit) (ast.Expr, ast.Expr) {
	var name, args ast.Expr
	for i, elt := range lit.Elts {
		switch e := elt.(type) {
		case *ast.KeyValueExpr:
			key, ok := e.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch key.Name {
			case cmdNameField:
				name = e.Value
			case cmdArgsField:
				args = e.Value
			}
		default:
			switch i {
			case 0:
				name = e
			case 1:
				args = e
			}
		}
	}
	return name, args
}

// isAppend is whether call is the builtin append with a slice to append to.
func isAppend(pass *analysis.Pass, call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || len(call.Args) == 0 {
		return false
	}
	b, isBuiltin := pass.TypesInfo.Uses[id].(*types.Builtin)
	return isBuiltin && b.Name() == "append"
}

// textOf is the constant text of an argument, or the constant prefix of a concatenation.
func textOf(pass *analysis.Pass, expr ast.Expr) argElem {
	if tv, ok := pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return argElem{text: constant.StringVal(tv.Value), full: true}
	}
	if b, ok := ast.Unparen(expr).(*ast.BinaryExpr); ok && b.Op.String() == "+" {
		left := textOf(pass, b.X)
		if !left.full {
			return left
		}
		right := textOf(pass, b.Y)
		return argElem{text: left.text + right.text, full: right.full}
	}
	return argElem{}
}
