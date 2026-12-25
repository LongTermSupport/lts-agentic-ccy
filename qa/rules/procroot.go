package rules

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const procOwner = "internal/procfs"

// ProcRoot keeps the process table behind the package that reads a gone process as one answer.
var ProcRoot = &analysis.Analyzer{
	Name: "project_proc_root",
	Doc: `project_proc_root flags the literal "/proc" or "/proc/", and a literal starting "/proc/%",
outside internal/procfs. An element of a composite literal is a list of names, such as the trees a
mount is refused under, and is not flagged.

A process that has gone answers a read "file not found" or "no such process", and code testing for
the first alone fails on the second. Through procfs.Dir both are fs.ErrNotExist.

Not caught: a root that arrives from a flag, the environment or a list and is then read with os, a
path written out for one numbered process, and a read by a language other than Go.

How to fix: read through procfs.Dir("").`,
	Run:        perPass(runProcRoot),
	ResultType: noResultType,
}

func runProcRoot(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), procOwner) {
		return
	}
	for _, file := range pass.Files {
		listed := map[ast.Expr]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				for _, element := range node.Elts {
					listed[element] = true
				}
			case *ast.BasicLit:
				if !listed[node] && isProcRoot(node) {
					pass.Reportf(node.Pos(), "open the process table through internal/procfs: a gone process has two answers")
				}
			}
			return true
		})
	}
}

func isProcRoot(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(lit.Value)
	// The second list opens a path formatted around a process id.
	roots, formats := []string{"/proc", "/proc/"}, []string{"/proc/%"}
	return err == nil && (slices.Contains(roots, value) ||
		slices.ContainsFunc(formats, func(prefix string) bool { return strings.HasPrefix(value, prefix) }))
}
