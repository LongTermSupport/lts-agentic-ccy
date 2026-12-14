package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// captureNames are the methods that read a pane's text: tmuxccy's CapturePane and the Capture of
// the readers built on it.
var captureNames = map[string]bool{"CapturePane": true, "Capture": true}

// stringMatchers are the strings functions that ask what a text says.
var stringMatchers = map[string]bool{
	"Contains": true, "ContainsAny": true, "ContainsRune": true, "HasPrefix": true, "HasSuffix": true,
	"Index": true, "IndexAny": true, "IndexByte": true, "IndexRune": true, "LastIndex": true,
	"EqualFold": true, "Count": true, "Cut": true, "CutPrefix": true, "CutSuffix": true,
}

// PaneTextMatched keeps the reading of a pane's text in internal/screen.
var PaneTextMatched = &analysis.Analyzer{
	Name: "project_pane_text_matched",
	Doc: `project_pane_text_matched flags, outside internal/screen and outside test files, a
strings matcher (Contains, HasPrefix, Index, EqualFold, Cut, ...) or a regexp Match or Find call
whose argument is a variable assigned from a CapturePane or Capture call.

Claude Code draws many screens, and a consumer that names the one it knows (a dialog's words, a
picker's footer) takes every other screen, one it has never seen included, as normal. Each fix so
far added one more name in one more package (#14, #50, #56, #152), and a seat sat on an Ask
dialog for 40 minutes because no reader knew it (#188). internal/screen owns what a pane shows:
screen.Classify and screen.ClaudeState say which screen it is, with a golden for each.

Not caught: a pane passed through another function first (strings.ToLower(pane), a helper that
returns part of it), a pane held in a struct field, and a text read from somewhere other than a
CapturePane call.

How to fix: ask internal/screen, and when it cannot say what the screen is, teach it there with
a golden capture; never add the words to the consumer.`,
	Run:        perPass(runPaneTextMatched),
	ResultType: noResultType,
}

func runPaneTextMatched(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), pkgs.screen) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		panes := paneVariables(pass, f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !matchesText(pass, call) {
				return true
			}
			for _, arg := range call.Args {
				if id, isIdent := arg.(*ast.Ident); isIdent && panes[pass.TypesInfo.ObjectOf(id)] {
					pass.Reportf(call.Pos(), "a pane's text is matched outside internal/screen: ask screen which screen it is, and teach screen a screen it does not know (project_pane_text_matched, #188)")
					break
				}
			}
			return true
		})
	}
}

// paneVariables are the variables of a file assigned the text of a CapturePane call.
func paneVariables(pass *analysis.Pass, f *ast.File) map[types.Object]bool {
	panes := map[types.Object]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) == 0 {
			return true
		}
		call, isCall := as.Rhs[0].(*ast.CallExpr)
		if !isCall || !captureNames[calledName(pass, call)] {
			return true
		}
		if id, isIdent := as.Lhs[0].(*ast.Ident); isIdent {
			if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
				panes[obj] = true
			}
		}
		return true
	})
	return panes
}

// calledName is the name of the function or method a call resolves to, "" when it resolves to none.
func calledName(pass *analysis.Pass, call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if fn, isFunc := pass.TypesInfo.ObjectOf(sel.Sel).(*types.Func); isFunc {
		return fn.Name()
	}
	return ""
}

// matchesText is whether call is a strings matcher or a regexp Match or Find method.
func matchesText(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, isFunc := pass.TypesInfo.ObjectOf(sel.Sel).(*types.Func)
	if !isFunc || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "strings":
		return stringMatchers[fn.Name()]
	case "regexp":
		return strings.HasPrefix(fn.Name(), "Match") || strings.HasPrefix(fn.Name(), "Find")
	}
	return false
}
