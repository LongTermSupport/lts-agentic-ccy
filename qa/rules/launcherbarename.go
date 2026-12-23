package rules

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

const launcherBareNameFix = " (project_launcher_bare_name): no lookup on PATH finds it, so a timer or any program without that shell cannot run it; take the installed path from registry.LauncherOf(getenv, prefix)"

// launcherAliases are the launchers a person starts by a shell alias.
var launcherAliases = map[string]bool{"ccy": true, "cc": true}

// execProgramArg is, for each os/exec function that names a program, which argument names it.
var execProgramArg = map[string]int{"Command": 0, "CommandContext": 1, "LookPath": 0}

// LauncherBareName keeps ccy and cc from being run by their alias.
var LauncherBareName = &analysis.Analyzer{
	Name: "project_launcher_bare_name",
	Doc: `project_launcher_bare_name flags a program named "ccy" or "cc" alone: the Name of a runner
Cmd literal, and the program of os/exec.Command, CommandContext or LookPath.

Both are shell aliases for a launcher installed outside PATH (internal/registry's table). The
session token failover read every token's usage by running "ccy": from its timer no such program
exists, so it judged the usage unreadable.

Test files are not judged: they name what a fake runner answers for.

Not caught: a name set on a Cmd after its literal, held in a variable, or passed to a shell in a
command string.

How to fix: registry.LauncherOf(getenv, "ccy"), and run the path it gives.`,
	Run:        perPass(runLauncherBareName),
	ResultType: noResultType,
}

func runLauncherBareName(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if program := namedProgram(pass, n); program != nil {
				if name, ok := constString(pass, program); ok && launcherAliases[name] {
					pass.Reportf(program.Pos(), "%q is a shell alias%s", name, launcherBareNameFix)
				}
			}
			return true
		})
	}
}

// namedProgram is the expression n names a program by, or nil.
func namedProgram(pass *analysis.Pass, n ast.Node) ast.Expr {
	switch n := n.(type) {
	case *ast.CallExpr:
		fn := calledFunc(pass, n)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
			return nil
		}
		if i, names := execProgramArg[fn.Name()]; names && i < len(n.Args) {
			return n.Args[i]
		}
	case *ast.CompositeLit:
		if tv, ok := pass.TypesInfo.Types[n]; ok && isCmdType(tv.Type) {
			return cmdField(n, cmdNameField, 0)
		}
	}
	return nil
}
