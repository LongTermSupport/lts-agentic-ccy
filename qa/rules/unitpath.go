package rules

import (
	"go/ast"
	"go/constant"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// localBinHome is a home directory as a unit spells it: systemd's %h, $HOME, a tilde or a
// /home/<user> path.
const localBinHome = `(?:%h|\$\{?HOME\}?|~|/home/[^/\s]+)/\.local/bin`

var (
	// runsLocalBin is a command named by its path under the user's ~/.local/bin.
	runsLocalBin = regexp.MustCompile(localBinHome + `/`)
	// localBinEntry is one PATH entry that is the user's ~/.local/bin, trailing slash removed.
	localBinEntry = regexp.MustCompile(`^` + localBinHome + `$`)
)

// UnitLocalBinPath flags a systemd unit text that runs a command from the user's ~/.local/bin and
// does not put that directory on its PATH.
var UnitLocalBinPath = &analysis.Analyzer{
	Name: "project_unit_local_bin_path",
	Doc: `project_unit_local_bin_path flags a string constant that is a systemd unit text with a
[Service] section, one of whose Exec*= lines names a command under the user's ~/.local/bin (as %h,
$HOME, ~ or /home/<user>), when no Environment= line of the unit sets a PATH with that directory
as one of its entries.

A user manager started at boot through linger gives its units systemd's default PATH, which has
no ~/.local/bin. The unit's own command is named by its full path and starts, but whatever it
runs by bare name, and every process it leaves behind, cannot find the user's commands:
ccy-sessions-restore.service restored sessions whose launcher ran ccy-teams by bare name, exit
127, and the session never came back (issue 635 of the repository the play lives in).

Judged: every constant string expression of the module, test files included, that is a
literal or is built from constants, once, on its whole text, so a unit written as pieces is read
as the text the pieces make. Not judged: a unit text assembled at run time, and a unit file that
is not a Go constant.

How to fix: add Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin to the unit's [Service]
section.`,
	Run:        perPass(runUnitLocalBinPath),
	ResultType: noResultType,
}

const unitLocalBinPathFix = "a systemd unit that runs a command from the user's ~/.local/bin without that directory on " +
	"its PATH, so what the command runs by bare name cannot find the user's commands when the user manager " +
	"started at boot (project_unit_local_bin_path): add Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin " +
	"to [Service]"

func runUnitLocalBinPath(pass *analysis.Pass) {
	for _, f := range pass.Files {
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

			if unitRunsLocalBinOffPath(constant.StringVal(value)) {
				pass.Reportf(n.Pos(), "%s", unitLocalBinPathFix)
			}

			return false
		})
	}
}

// unitRunsLocalBinOffPath is whether text is a unit with a service section that runs a command
// under ~/.local/bin and sets no PATH holding that directory.
func unitRunsLocalBinOffPath(text string) bool {
	if !strings.Contains(text, "[Service]") {
		return false
	}

	runs, onPath := false, false

	for _, line := range strings.Split(text, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}

		switch {
		case strings.HasPrefix(key, "Exec") && runsLocalBin.MatchString(value):
			runs = true
		case key == "Environment" && environmentPathHasLocalBin(value):
			onPath = true
		}
	}

	return runs && !onPath
}

// environmentPathHasLocalBin is whether an Environment= value, one or several quoted or bare
// assignments, sets PATH with ~/.local/bin as one of its entries.
func environmentPathHasLocalBin(value string) bool {
	for _, assignment := range strings.Fields(value) {
		path, isPath := strings.CutPrefix(strings.Trim(assignment, `"'`), "PATH=")
		if !isPath {
			continue
		}

		for _, entry := range strings.Split(path, ":") {
			if localBinEntry.MatchString(strings.TrimSuffix(entry, "/")) {
				return true
			}
		}
	}

	return false
}
