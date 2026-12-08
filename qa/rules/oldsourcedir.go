package rules

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// oldSourceDir is the directory ccy's Go code lived in before it moved up to the checkout root.
// The rule's own text spells it in pieces, so the rule does not flag itself.
const oldSourceDir = "src-go"

// OldSourceDir flags a path under the directory the Go code moved up out of.
var OldSourceDir = &analysis.Analyzer{
	Name: "project_old_source_dir",
	Doc: `project_old_source_dir flags, in every file of the module (test files included), a string
literal that contains ` + oldSourceDir + `/: a path under the directory ccy's Go code lived in
before it moved up to the checkout root.

That directory is gone, so a path that names it opens nothing: a test that read the launcher
front's source as ` + oldSourceDir + `/internal/ccylaunch/front.go under the checkout root failed
with "no such file". A message that tells a person where to add a file names a place that is not
there either.

Not judged: comments, and a path built from separate pieces. Not caught: a path assembled at run
time.

How to fix: name the path from the checkout root, where the code now is
(internal/ccylaunch/front.go); a path in another repository names that repository.`,
	Run:        perPass(runOldSourceDir),
	ResultType: noResultType,
}

const oldSourceDirFix = "a path under the old " + oldSourceDir + "/ directory, which the Go code moved up out of, so it opens " +
	"nothing (project_old_source_dir): name the path from the checkout root"

func runOldSourceDir(pass *analysis.Pass) {
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && namesOldSourceDir(lit) {
				pass.Reportf(lit.Pos(), "%s", oldSourceDirFix)
			}
			return true
		})
	}
}

// namesOldSourceDir is whether lit is a string literal containing a path under oldSourceDir.
func namesOldSourceDir(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	return strings.Contains(s, oldSourceDir+"/")
}
