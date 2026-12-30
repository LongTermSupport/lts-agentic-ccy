package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// FuzzyListFilter keeps every list filtering on what is typed.
var FuzzyListFilter = &analysis.Analyzer{
	Name: "project_fuzzy_list_filter",
	Doc: `project_fuzzy_list_filter flags a ui.Picker literal whose Runner is not
listfilter.Literal(...).

fzf, which the kit's list runs, matches fuzzily unless told otherwise: a typed word listed every
session card with its letters somewhere in order.

Test files are not judged: their lists are answered by a fake.

Not caught: a Picker built by new, a Runner set after the literal, and fzf run without the kit's
list (ast-grep's ccy-bash-fuzzy-list-filter judges the shell scripts).

How to fix: Runner: listfilter.Literal(runner).`,
	Run:        perPass(runFuzzyListFilter),
	ResultType: noResultType,
}

func runFuzzyListFilter(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && isKitPicker(pass, lit) && !filtersLiterally(pass, lit) {
				pass.Reportf(lit.Pos(), "a list whose filter is fuzzy (project_fuzzy_list_filter): give it Runner: listfilter.Literal(runner)")
			}
			return true
		})
	}
}

func isKitPicker(pass *analysis.Pass, lit *ast.CompositeLit) bool {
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
	if !ok || named.Obj().Name() != "Picker" || named.Obj().Pkg() == nil {
		return false
	}
	return ownedBy(named.Obj().Pkg().Path(), "lts-agentic-go-kit/ui")
}

func filtersLiterally(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, isIdent := kv.Key.(*ast.Ident); !isIdent || key.Name != "Runner" {
			continue
		}
		call, ok := ast.Unparen(kv.Value).(*ast.CallExpr)
		if !ok {
			return false
		}
		fn := calledFunc(pass, call)
		return fn != nil && fn.Pkg() != nil && fn.Name() == "Literal" && ownedBy(fn.Pkg().Path(), "internal/listfilter")
	}
	return false
}
