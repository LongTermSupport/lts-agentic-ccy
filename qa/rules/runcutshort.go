package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const runCutShortFix = " (project_run_cut_short): a run the runner cut short, by its deadline or by a process left holding the output, is not the command's own exit; take res.CutShort() first"

// RunCutShort keeps a run's exit code from being read without its cut-short verdicts.
var RunCutShort = &analysis.Analyzer{
	Name: "project_run_cut_short",
	Doc: `project_run_cut_short flags a function that reads the Code of the QA module's proc.Result
and neither calls its CutShort nor reads both its TimedOut and its Leftover.

A command that ends with a process it started still holding its output leaves a Code of its own,
0 included, and Leftover set: read alone, the Code says the command did what was asked. A killed
run has Code -1 and TimedOut set: read alone, it is reported as the command's own failure.

The runner's own package and test files are not judged.

Not caught: a Result whose Code is never read and whose output is trusted, and one whose verdicts
are read in a function that does not use them. It is judged per declaration, so a function that
takes CutShort on one Result and reads the Code of another passes.

How to fix: if err := res.CutShort(); err != nil, before the Code.`,
	Run:        perPass(runRunCutShort),
	ResultType: noResultType,
}

func runRunCutShort(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), pkgs.proc) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			judgeResultReads(pass, decl)
		}
	}
}

// judgeResultReads reports each Code read in decl unless decl also takes the verdicts.
func judgeResultReads(pass *analysis.Pass, decl ast.Decl) {
	var codes []token.Pos
	read := map[string]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if member := resultMember(pass, sel); member == "Code" {
			codes = append(codes, sel.Pos())
		} else if member != "" {
			read[member] = true
		}
		return true
	})
	if read["CutShort"] || (read["TimedOut"] && read["Leftover"]) {
		return
	}
	for _, pos := range codes {
		pass.Reportf(pos, "proc.Result.Code read without the run's cut-short verdicts%s", runCutShortFix)
	}
}

// resultMember is the field or method of proc.Result that sel selects, or "".
func resultMember(pass *analysis.Pass, sel *ast.SelectorExpr) string {
	switch obj := pass.TypesInfo.Uses[sel.Sel].(type) {
	case *types.Var:
		if obj.IsField() && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), pkgs.proc) && isFieldOf(obj, "Result") {
			return obj.Name()
		}
	case *types.Func:
		if recv := obj.Signature().Recv(); recv != nil && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), pkgs.proc) && obj.Name() == "CutShort" {
			return obj.Name()
		}
	}
	return ""
}
