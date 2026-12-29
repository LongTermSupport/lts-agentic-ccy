package rules

import (
	"go/ast"
	"path"

	"golang.org/x/tools/go/analysis"
)

const (
	gitProgram  = "git"
	gitEnvOwner = "internal/gitenv"
	// Unset is never set by position: a positional Cmd literal names every field.
	cmdUnsetName     = "Unset"
	cmdUnsetPosition = -1
)

// GitCallerEnv keeps the caller's repository variables off every git command the Go code builds.
var GitCallerEnv = &analysis.Analyzer{
	Name: "project_git_caller_env",
	Doc: `project_git_caller_env flags, outside tests, an execx.Cmd that runs git without
Unset: gitenv.Vars(), and any os/exec command that runs git.

A git hook, or a wrapper round git, hands its repository variables to what it starts, and git
answers from them whatever directory it is asked about (issue 318).

Not caught: git run by a shell, and a program name the source does not spell.

How to fix: name Unset: gitenv.Vars() in the execx.Cmd literal.`,
	Run:        perPass(runGitCallerEnv),
	ResultType: noResultType,
}

func runGitCallerEnv(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				if isCmdType(pass.TypesInfo.TypeOf(node)) && cmdRunsGit(pass, node) && !unsetsGitEnv(pass, node) {
					reportGitCallerEnv(pass, node)
				}
			case *ast.CallExpr:
				if execRunsGit(pass, node) {
					reportGitCallerEnv(pass, node)
				}
			}
			return true
		})
	}
}

func reportGitCallerEnv(pass *analysis.Pass, at ast.Node) {
	pass.Reportf(at.Pos(), "this git command keeps the caller's repository variables: build it as an execx.Cmd with Unset: gitenv.Vars()")
}

func isGitName(pass *analysis.Pass, e ast.Expr) bool {
	s, ok := constString(pass, e)
	return ok && path.Base(s) == gitProgram
}

func cmdRunsGit(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	name := cmdField(lit, cmdNameField, 0)
	return name != nil && isGitName(pass, name)
}

// unsetsGitEnv is whether the literal's Unset is a call of gitenv.Vars.
func unsetsGitEnv(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	value := cmdField(lit, cmdUnsetName, cmdUnsetPosition)
	if value == nil {
		return false
	}
	call, ok := ast.Unparen(value).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(pass, call)
	return fn != nil && fn.Name() == "Vars" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), gitEnvOwner) && isPlainFunc(fn)
}

// execRunsGit is whether the call is os/exec's Command or CommandContext of git.
func execRunsGit(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	switch {
	case isPkgFunc(fn, "os/exec", "Command"):
		return len(call.Args) > 0 && isGitName(pass, call.Args[0])
	case isPkgFunc(fn, "os/exec", "CommandContext"):
		return len(call.Args) > 1 && isGitName(pass, call.Args[1])
	}
	return false
}
