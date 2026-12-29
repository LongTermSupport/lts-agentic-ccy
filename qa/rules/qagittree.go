package rules

import (
	"go/ast"
	"go/constant"

	"golang.org/x/tools/go/analysis"
)

// QAGitTree keeps the QA module's git commands to a tree whose root was checked.
var QAGitTree = &analysis.Analyzer{
	Name: "project_qa_git_tree",
	Doc: `project_qa_git_tree flags a git argv built in the QA module.

git answers for the work tree it finds from the directory it runs in. In a root that is not that
tree's top level (a copy of a commit inside another checkout) it answers for the outer tree, and
a gate judges files that are not the root's (issue 308).

Flagged, in files of the QA module that are not tests: a slice literal whose first element is
"git", written out or as a constant.

Not caught: a program name held in a variable, and git run by a test file, so a suite that lists
this checkout's files through a bare git is not seen.

How to fix: tree, err := gittree.Open(ctx, runner, filepath.EvalSymlinks, root), then
tree.Cmd(args...) (the kit's qakit/gittree).`,
	Run:        perPass(runQAGitTree),
	ResultType: noResultType,
}

func runQAGitTree(pass *analysis.Pass) {
	if !inTree(pass.Pkg.Path(), pkgs.qa) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || len(lit.Elts) == 0 {
				return true
			}
			if value := pass.TypesInfo.Types[lit.Elts[0]].Value; value != nil && value.Kind() == constant.String && constant.StringVal(value) == "git" {
				pass.Reportf(lit.Pos(), "git command built outside gittree (project_qa_git_tree): open the root with gittree.Open and use the Tree's Cmd")
			}
			return true
		})
	}
}
