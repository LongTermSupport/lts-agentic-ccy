package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"path"

	"golang.org/x/tools/go/analysis"
)

// FuzzyListFilter keeps every list filtering on what is typed.
var FuzzyListFilter = &analysis.Analyzer{
	Name: "project_fuzzy_list_filter",
	Doc: `project_fuzzy_list_filter flags a ui.Picker literal whose Runner is not
listfilter.Literal(...), and fzf run directly instead of through the kit's list.

fzf, which the kit's list runs, matches fuzzily unless told otherwise: a typed word listed every
session card with its letters somewhere in order.

Test files are not judged: their lists are answered by a fake.

Not caught: a Picker built by new, a Runner set after the literal, and fzf named by a value that
is not a constant (ast-grep's ccy-bash-fuzzy-list-filter judges the shell scripts).

How to fix: the kit's list with Runner: listfilter.Literal(runner).`,
	Run:        perPass(runFuzzyListFilter),
	ResultType: noResultType,
}

func runFuzzyListFilter(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				if isKitType(pass, node, "lts-agentic-go-kit/ui", "Picker") && !filtersLiterally(pass, node) {
					pass.Reportf(node.Pos(), "a list whose filter is fuzzy (project_fuzzy_list_filter): give it Runner: listfilter.Literal(runner)")
				}
				if isKitType(pass, node, "lts-agentic-go-kit/execx", "Cmd") && namesFzf(pass, field(node, "Name")) {
					reportDirectFzf(pass, node)
				}
			case *ast.CallExpr:
				if namesFzf(pass, execProgram(pass, node)) {
					reportDirectFzf(pass, node)
				}
			}
			return true
		})
	}
}

func reportDirectFzf(pass *analysis.Pass, n ast.Node) {
	pass.Reportf(n.Pos(), "fzf run directly, where its filter is fuzzy (project_fuzzy_list_filter): use the kit's list with Runner: listfilter.Literal(runner)")
}

// execProgram is the program argument of an os/exec Command or CommandContext call, or nil.
func execProgram(pass *analysis.Pass, call *ast.CallExpr) ast.Expr {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
		return nil
	}
	at := map[string]int{"Command": 0, "CommandContext": 1}
	i, ok := at[fn.Name()]
	if !ok || len(call.Args) <= i {
		return nil
	}
	return call.Args[i]
}

// namesFzf is whether e is a constant naming fzf, by name or path.
func namesFzf(pass *analysis.Pass, e ast.Expr) bool {
	if e == nil {
		return false
	}
	v := pass.TypesInfo.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return false
	}
	name := path.Base(constant.StringVal(v))
	return name == "fzf" || name == "fzf-tmux"
}

// field is the value a keyed literal gives the field name, or nil.
func field(lit *ast.CompositeLit, name string) ast.Expr {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, isIdent := kv.Key.(*ast.Ident); isIdent && key.Name == name {
			return kv.Value
		}
	}
	return nil
}

func isKitType(pass *analysis.Pass, lit *ast.CompositeLit, pkg, typeName string) bool {
	tv, ok := pass.TypesInfo.Types[lit]
	if !ok {
		return false
	}
	t := tv.Type
	// A literal elided inside a []*ui.Picker literal is typed as the pointer.
	if p, isPtr := t.Underlying().(*types.Pointer); isPtr {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Name() != typeName || named.Obj().Pkg() == nil {
		return false
	}
	return ownedBy(named.Obj().Pkg().Path(), pkg)
}

func filtersLiterally(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	runner := field(lit, "Runner")
	if runner == nil {
		return false
	}
	call, ok := ast.Unparen(runner).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(pass, call)
	return fn != nil && fn.Pkg() != nil && fn.Name() == "Literal" && ownedBy(fn.Pkg().Path(), "internal/listfilter")
}
