package rules

import (
	"go/ast"
	"path"

	"golang.org/x/tools/go/analysis"
)

const launcherBareNameFix = " (project_launcher_bare_name): no lookup on PATH finds it, so a timer or any program without that shell cannot run it; take the installed path from registry.LauncherOf(getenv, prefix)"

// launcherAliases are the launchers a person starts by a shell alias.
var launcherAliases = map[string]bool{"ccy": true, "cc": true}

// programWrappers run the program one of their arguments names, looked up on PATH like any other.
var programWrappers = map[string]bool{"env": true, "nice": true, "nohup": true, "setsid": true, "sudo": true, "systemd-run": true, "timeout": true}

// execProgramArg is, for each os/exec function that names a program, which argument names it.
var execProgramArg = map[string]int{"Command": 0, "CommandContext": 1, "LookPath": 0}

// LauncherBareName keeps ccy and cc from being run by their alias.
var LauncherBareName = &analysis.Analyzer{
	Name: "project_launcher_bare_name",
	Doc: `project_launcher_bare_name flags a program named "ccy" or "cc" alone: the Name of a runner
Cmd literal, and the program of os/exec.Command, CommandContext or LookPath. When that program
is a wrapper (env, nice, nohup, setsid, sudo, systemd-run, timeout), every argument is judged
too, since the wrapper looks its program up the same way. "cc" here means the launcher: nothing
in this repository runs the C compiler by that name.

Both are shell aliases for a launcher installed outside PATH (internal/registry's table). The
session token failover read every token's usage by running "ccy": from its timer no such program
exists, so it judged the usage unreadable.

Test files are not judged: they name what a fake runner answers for.

Not caught: a name set on a Cmd after its literal, held in a variable, passed to a shell in a
command string, or run by a wrapper not listed above.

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
			for _, program := range namedPrograms(pass, n) {
				if name, ok := constString(pass, program); ok && launcherAliases[name] {
					pass.Reportf(program.Pos(), "%q is a shell alias%s", name, launcherBareNameFix)
				}
			}
			return true
		})
	}
}

// namedPrograms is every expression n may name a program by: its program, and, when that is a
// wrapper, each of its arguments.
func namedPrograms(pass *analysis.Pass, n ast.Node) []ast.Expr {
	program, args := commandOf(pass, n)
	if program == nil {
		return nil
	}
	named := []ast.Expr{program}
	if name, ok := constString(pass, program); ok && programWrappers[path.Base(name)] {
		for _, arg := range args {
			named = append(named, flatten(pass, arg)...)
		}
	}
	return named
}

// commandOf is the program and the arguments of the command n builds; a nil program when it
// builds none.
func commandOf(pass *analysis.Pass, n ast.Node) (ast.Expr, []ast.Expr) {
	switch n := n.(type) {
	case *ast.CallExpr:
		fn := calledFunc(pass, n)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
			break
		}
		if i, names := execProgramArg[fn.Name()]; names && i < len(n.Args) {
			return n.Args[i], n.Args[i+1:]
		}
	case *ast.CompositeLit:
		if tv, ok := pass.TypesInfo.Types[n]; ok && isCmdType(tv.Type) {
			name, args := cmdNameArgs(n)
			return name, []ast.Expr{args}
		}
	}
	return nil, nil
}
