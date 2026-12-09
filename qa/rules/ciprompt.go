package rules

import (
	"go/ast"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// CIPathNoPrompt flags a wait on input in the non-interactive path.
var CIPathNoPrompt = &analysis.Analyzer{
	Name: "project_ci_path_no_prompt",
	Doc: `project_ci_path_no_prompt flags, in the non-interactive path of internal/ccylaunch (ci.go and
the ci_*.go files, test files excepted), every use of os.Stdin and of a field named Stdin: the
ways the front reads a person's answer.

A CI job has nobody to answer. The path was built so that every question the desktop launcher asks is
a declared input that fails fast, naming itself (Plan 00009); a read of input on the path is a
question it would wait on, and the job would hang until the runner's timeout kills it.

Not caught: input read through a value handed in from another file; the path takes none.

How to fix: make the input a declared one (an environment variable or an argument) and fail with
exit 78 or 64 naming it when it is missing.`,
	Run:        perPass(runCIPathNoPrompt),
	ResultType: noResultType,
}

const ciPromptFix = "the non-interactive path waits on input (project_ci_path_no_prompt): a CI job has nobody to answer; " +
	"make it a declared input that fails fast naming itself"

func ciPathFile(name string) bool {
	base := filepath.Base(name)

	return !strings.HasSuffix(base, "_test.go") && (base == "ci.go" || strings.HasPrefix(base, "ci_"))
}

func runCIPathNoPrompt(pass *analysis.Pass) {
	if !ownedBy(pass.Pkg.Path(), "internal/ccylaunch") {
		return
	}

	for _, f := range pass.Files {
		if !ciPathFile(pass.Fset.File(f.Pos()).Name()) {
			continue
		}

		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Stdin" {
				pass.Reportf(sel.Pos(), "%s", ciPromptFix)
			}

			return true
		})
	}
}
