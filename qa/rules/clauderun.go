package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// TeamchatClaudeRun keeps every teamchat claude run beside the environment that keeps its
// Claude Code the only one in the run.
var TeamchatClaudeRun = &analysis.Analyzer{
	Name: "project_teamchat_claude_run",
	Doc: `project_teamchat_claude_run requires onesession.Env where a teamchat claude run is built.

teamchat serves one Claude Code per run. Claude Code starts a second one by itself (agent view's
daemon), which the host seat did not turn off: the seat's sends went to the idle first process.

Flagged, in files that are not tests: a slice literal or a call's arguments with "run"
directly followed by "--claude" (written out or as constants), in a declaration that does not
use internal/onesession's Env.

Not caught: the two words assembled apart, and an Env that is read but not given to the run.

How to fix: add onesession.Env() to the environment of the command that runs those words.`,
	Run:        perPass(runTeamchatClaudeRun),
	ResultType: noResultType,
}

func runTeamchatClaudeRun(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			var runs []token.Pos
			forced := false
			ast.Inspect(decl, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if runsClaude(pass, n.Elts) {
						runs = append(runs, n.Pos())
					}
				case *ast.CallExpr:
					if runsClaude(pass, n.Args) {
						runs = append(runs, n.Pos())
					}
				case *ast.Ident:
					fn, ok := pass.TypesInfo.Uses[n].(*types.Func)
					if ok && fn.Name() == "Env" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), pkgs.onesession) {
						forced = true
					}
				}
				return true
			})
			for _, at := range runs {
				if !forced {
					pass.Reportf(at, "a teamchat claude run without onesession.Env: Claude Code can start a second process in the run")
				}
			}
		}
	}
}

// runsClaude is whether the words hold "run" directly followed by "--claude".
func runsClaude(pass *analysis.Pass, words []ast.Expr) bool {
	previous := ""
	for _, element := range words {
		word := ""
		if value := pass.TypesInfo.Types[element].Value; value != nil && value.Kind() == constant.String {
			word = constant.StringVal(value)
		}
		if previous == "run" && word == "--claude" {
			return true
		}
		previous = word
	}
	return false
}
