// Package rules holds ccy's project rules (Defence Before Fix): go/analysis analyzers for the
// defect classes the ccy-teams and ccy-sessions ports hit. A reference such as `fedora-desktop#264`
// or `Plan 00266` in a rule's text names an issue or plan of the public fedora-desktop repository
// (https://github.com/LongTermSupport/fedora-desktop), where ccy was written and the defect found;
// ccy's own plans are cited by path. Each rule is proven alone on a fixture reproducing the defect
// (testdata) and run over this module by go-qa, which loads the driver that registers All
// (qa/go-qa.toml, [analyzers]).
//
// The tables below are the rules' data: which package owns which seam, and the narrow, reasoned
// exceptions. Nothing is suppressed in the code under check.
package rules

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	kitrules "github.com/LongTermSupport/lts-agentic-go-kit/qa/rules"
	"golang.org/x/tools/go/analysis"
)

// noResult is what every rule hands the analysis framework: the rules only report.
type noResult struct{}

var noResultType = reflect.TypeFor[noResult]()

// perPass adapts a reporting function to an analyzer's Run.
func perPass(run func(*analysis.Pass)) func(*analysis.Pass) (any, error) {
	return func(pass *analysis.Pass) (any, error) {
		run(pass)
		return noResult{}, nil
	}
}

// All is every rule, in the order the driver registers them.
func All() []*analysis.Analyzer {
	return []*analysis.Analyzer{
		TmuxTargets, TmuxCommandWord, RefusalKind, ContainerPidsLimit, RowKind, SessionKind,
		SeatMemberType, SubmitUnchecked, StartDecision, ScreenStateCompared, TmuxGoneText,
		ConversationRecord, RecordFileByName, SelectorParse, SeatNumberText, TeamchatRootRead,
		CheckoutConfigPin, RecordLauncherExec, PinRecordUnconfirmed, CheckoutPathSeam,
		TranscriptLauncher, RecordRemovedOffEnd, CheckoutRootClimb,
		OldSourceDir, CIPathNoPrompt, ToolMissingSkip, PaneTextMatched, UnitLocalBinPath,
		PythonBytecode, StatErrorIsAbsence, UnitNameLiteral, TeamchatClaudeRun, VerdictInChildStatus,
		LauncherBareName, RunCutShort, QAGitTree, LauncherSerialTest,
		GitCallerEnv, FlockOwner, ProcRoot, TestDeadline, CleanupWaitContext, TmuxNameField, FuzzyListFilter,
		// The kit's own rules for the kit's exit status, run here rather than written twice.
		kitrules.ExitAnswer, kitrules.ExitFoldedToAbsence,
	}
}

// ownedBy is whether the package path (the test variants of it included) is owner, matched
// as a path suffix on a whole element so the fixtures and the real module share the table.
func ownedBy(pkgPath, owner string) bool {
	path := pkgPath
	if i := strings.IndexByte(path, ' '); i >= 0 {
		path = path[:i]
	}
	path = strings.TrimSuffix(path, "_test")
	return path == owner || strings.HasSuffix(path, "/"+owner)
}

// ownedByAny is whether the package path is any of the owners.
func ownedByAny(pkgPath string, owners []string) bool {
	return slices.ContainsFunc(owners, func(o string) bool { return ownedBy(pkgPath, o) })
}

// funcName is the name an allowance row uses for a declaration: "func" or "Type.method",
// and "" for a package-level declaration that is not a function.
func funcName(decl ast.Decl) string {
	fd, ok := decl.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	recv := fd.Recv.List[0].Type
	if star, isStar := recv.(*ast.StarExpr); isStar {
		recv = star.X
	}
	if idx, isIdx := recv.(*ast.IndexExpr); isIdx {
		recv = idx.X
	}
	if id, isIdent := recv.(*ast.Ident); isIdent {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// isTestFile is whether the file is a _test.go file.
func isTestFile(pass *analysis.Pass, f *ast.File) bool {
	return strings.HasSuffix(filepath.Base(pass.Fset.Position(f.Pos()).Filename), "_test.go")
}

// calledFunc is the function a call expression calls, or nil for a conversion, a builtin or
// a call through a value.
func calledFunc(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = fn.Sel
	case *ast.Ident:
		id = fn
	default:
		return nil
	}
	f, ok := pass.TypesInfo.Uses[id].(*types.Func)
	if !ok {
		return nil
	}
	return f
}

// isPkgFunc is whether f is the package-level function pkgPath.name (not a method).
func isPkgFunc(f *types.Func, pkgPath, name string) bool {
	if f == nil || f.Pkg() == nil || f.Pkg().Path() != pkgPath || f.Name() != name {
		return false
	}
	sig, ok := f.Type().(*types.Signature)
	return ok && sig.Recv() == nil
}
