package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"path"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// CheckoutRootClimb flags the checkout root found by counting ".." elements.
var CheckoutRootClimb = &analysis.Analyzer{
	Name: "project_checkout_root_climb",
	Doc: `project_checkout_root_climb flags, in every file of the module (test files included), a
path that finds the checkout by a hand-counted climb from the package directory: a call of
path/filepath.Join or path.Join whose leading constant arguments join to two or more ".."
elements (Join("..", "..", ...), Join(up, up), Join("../..", ...)), and a string literal that
starts with "../../" or is "../..".

A climb counts the package's depth below the checkout by hand, so it silently points outside
the checkout when the package moves: when ccy's Go code moved up to the checkout root, every test that
found the checkout as filepath.Join("..", "..", "..") opened a path beside the checkout instead
(the launcher at /files/var/local/claude-yolo/claude-yolo) and failed, or worse, could read a
same-named file that happened to be there.

Not judged: a single "..", a climb that starts from a named directory (Join(dir, "..", "..")),
and os.Symlink's first argument, which is a link's target, not a path opened from the package.
Not caught: a climb built at run time, or by repeated filepath.Dir of the working directory.

How to fix: take the checkout root from internal/modroot (modroot.Dir(t) in a test, modroot.Find
elsewhere; qa/internal/reporoot in the QA module, which cannot import it), which walks up to the
go.mod that declares the repository's root module, and join the path under it.`,
	Run:        perPass(runCheckoutRootClimb),
	ResultType: noResultType,
}

const checkoutRootClimbFix = "the checkout found by a hand-counted climb of \"..\" elements, which points outside the checkout once the " +
	"package moves (project_checkout_root_climb): take the root from internal/modroot (modroot.Dir(t)), or in the QA module " +
	"qa/internal/reporoot (reporoot.Dir(t)), and join the path under it"

// climbUp is the climb the rule flags: two parent elements, as a slash path. It is spelt in
// pieces, so the rule does not flag itself where it runs over the QA module.
const climbUp = ".." + "/" + ".."

func runCheckoutRootClimb(pass *analysis.Pass) {
	for _, f := range pass.Files {
		linkTargets := map[ast.Expr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				return judgeClimbCall(pass, x, linkTargets)
			case *ast.BasicLit:
				if !linkTargets[x] && climbLiteral(x) {
					pass.Reportf(x.Pos(), "%s", checkoutRootClimbFix)
				}
			}
			return true
		})
	}
}

// judgeClimbCall reports a join whose leading constants climb, and records os.Symlink's target;
// it is whether to look inside the call (a reported join is not judged twice).
func judgeClimbCall(pass *analysis.Pass, call *ast.CallExpr, linkTargets map[ast.Expr]bool) bool {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil {
		return true
	}
	switch {
	case fn.Pkg().Path() == "os" && fn.Name() == "Symlink" && len(call.Args) > 0:
		linkTargets[ast.Unparen(call.Args[0])] = true
	case fn.Name() == "Join" && (fn.Pkg().Path() == "path/filepath" || fn.Pkg().Path() == "path"):
		if climbs(leadingConstants(pass, call.Args)) {
			pass.Reportf(call.Pos(), "%s", checkoutRootClimbFix)
			return false
		}
	}
	return true
}

// leadingConstants is the constant string arguments before the first that is not one.
func leadingConstants(pass *analysis.Pass, args []ast.Expr) []string {
	var pieces []string
	for _, arg := range args {
		tv, ok := pass.TypesInfo.Types[arg]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
			break
		}
		pieces = append(pieces, constant.StringVal(tv.Value))
	}
	return pieces
}

// climbs is whether the pieces, joined, start with two parent elements.
func climbs(pieces []string) bool {
	if len(pieces) == 0 {
		return false
	}
	joined := path.Join(pieces...)
	return joined == climbUp || strings.HasPrefix(joined, climbUp+"/")
}

// climbLiteral is whether lit is a string literal starting with a climb of two parents.
func climbLiteral(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	return s == climbUp || strings.HasPrefix(s, climbUp+"/")
}
