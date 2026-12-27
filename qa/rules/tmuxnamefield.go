package rules

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const tmuxName = "#{session_name}"

// TmuxNameField keeps a tmux format's session name ended by the one character a name cannot hold.
var TmuxNameField = &analysis.Analyzer{
	Name: "project_tmux_name_field",
	Doc: `project_tmux_name_field flags a tmux format whose session name cannot be told from the fields after it.

A session name may hold a space and most other characters, so a line split at one of those is
split inside the name. tmux replaces ':' in a name with '_', so ':' ends the field exactly. A
name followed by one space and one last field is safe too, split at the last space.

Judged per string literal outside tests. Not caught: a format whose name and next character
sit in different literals. ast-grep's ccy-bash-tmux-name-field judges the shell scripts.

How to fix: write "#{session_name}:#{...}" and split at the first ':'.`,
	Run:        perPass(runTmuxNameField),
	ResultType: noResultType,
}

func runTmuxNameField(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			// The parser has already accepted the literal, so it unquotes.
			if text, err := strconv.Unquote(lit.Value); err == nil && !nameFieldsEnded(text) {
				pass.Reportf(lit.Pos(), "end a session name with ':' in a tmux format, the one character a name cannot hold")
			}
			return true
		})
	}
}

// nameFieldsEnded says whether each session name in the format is last, followed by ':', or
// followed by one space and one last field, which a split at the last space takes off.
func nameFieldsEnded(format string) bool {
	parts := strings.Split(format, tmuxName)
	for _, after := range parts[1:] {
		rest, spaced := strings.CutPrefix(after, " ")
		if after != "" && !strings.HasPrefix(after, ":") && (!spaced || strings.Contains(rest, " ")) {
			return false
		}
	}
	return true
}
