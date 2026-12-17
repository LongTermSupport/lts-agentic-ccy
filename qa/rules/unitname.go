package rules

import (
	"go/ast"
	"go/constant"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// unitNamesHome is the one package that writes the boot units' names out.
const unitNamesHome = "internal/unitnames"

// This file knows the names it looks for, and cannot import internal/unitnames from the qa
// module. A constant copy of them would be a copy the rule itself reads, so each is built at run
// time from its stem, and unitname_test.go pins what the stems build to the names hosts hold.
var (
	// bootUnitNames are the three units that finish a machine restart.
	bootUnitNames = []string{unitName("restore"), unitName("set-going"), unitName("post-boot")}
	// unitRestoreName is the restore, the unit whose drop-in carries the passphrase file.
	unitRestoreName = unitName("restore")
	// unitPassphraseEnv is the variable that drop-in sets.
	unitPassphraseEnv = strings.ToUpper(strings.Join([]string{"ccy", "restore", "ssh", "passphrase", "file"}, "_"))
)

// unitName is the unit a stem names.
func unitName(stem string) string {
	return "ccy-sessions-" + stem + ".service"
}

// UnitNameLiteral flags the name of a boot unit, the passphrase drop-in or its variable written
// out anywhere but internal/unitnames.
var UnitNameLiteral = &analysis.Analyzer{
	Name: "project_unit_name_literal",
	Doc: `project_unit_name_literal flags a constant string that is the name of the restore, the
set-going or the post-boot unit, a path whose last element is one, the restore's passphrase drop-in
path, or the variable that drop-in sets, outside internal/unitnames.

The units order themselves by each other's names, and the installing play, the launcher's checks and
the verbs that read the restore's state each wrote the name out for themselves. A rename then breaks
whichever copy was not found, silently: an ordering line that points at nothing is a unit that
starts too early, and nothing says so (plan 00023).

Judged: every constant string expression of the module that is a literal or is built from
constants, once, on its whole text, test files excluded and internal/unitnames excluded, which is
where the names are defined and pinned. Not judged: prose that merely mentions a unit (a message,
a comment), because its whole text is not a name; a unit that is not one of the three; a name
assembled at run time.

How to fix: take the name from internal/unitnames (unitnames.RestoreService and its siblings,
UnlockDropIn, UnlockFileEnv), and join a path with it.`,
	Run:        perPass(runUnitNameLiteral),
	ResultType: noResultType,
}

const unitNameLiteralFix = "a boot unit's name, its drop-in path or the drop-in's variable written out where " +
	"internal/unitnames defines it (project_unit_name_literal): take it from unitnames, so a rename reaches every use"

func runUnitNameLiteral(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), unitNamesHome) {
		return
	}

	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}

		ast.Inspect(f, func(n ast.Node) bool {
			expr, isExpr := n.(ast.Expr)
			if !isExpr {
				return true
			}

			switch expr.(type) {
			case *ast.BasicLit, *ast.BinaryExpr:
			default:
				return true
			}

			value := pass.TypesInfo.Types[expr].Value
			if value == nil || value.Kind() != constant.String {
				return true
			}

			if isBootUnitName(constant.StringVal(value)) {
				pass.Reportf(n.Pos(), "%s", unitNameLiteralFix)
			}

			return false
		})
	}
}

// isBootUnitName is whether the whole text is a boot unit's name, a path ending in one, the
// passphrase drop-in's path or its variable.
func isBootUnitName(text string) bool {
	if text == unitPassphraseEnv {
		return true
	}

	if slices.Contains(bootUnitNames, text[strings.LastIndex(text, "/")+1:]) {
		return true
	}

	return strings.HasSuffix(text, unitRestoreName+".d/ssh-unlock.conf")
}
