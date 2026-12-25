package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// A launcher test that does not call t.Parallel is flagged, a subtest's call included; the one
// the table names, TestMain and a helper are not.
func TestLauncherSerialTest(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), LauncherSerialTest, "serialtest/internal/ccylaunch")
}

// staleSerialRows is each name of the table that is no test of the package in dir, or is one
// that calls t.Parallel and so needs no exemption.
func staleSerialRows(t *testing.T, dir string, table map[string]string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	serial := map[string]bool{}
	for _, name := range files {
		file, parseErr := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				serial[fn.Name.Name] = !slices.ContainsFunc(fn.Body.List, isParallelStatement)
			}
		}
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(table)), func(name string) bool { return serial[name] })
}

// isParallelStatement is whether the statement is a call of a method named Parallel.
func isParallelStatement(stmt ast.Stmt) bool {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Parallel"
}

func TestStaleSerialRowsNamesAMissingAndAParallelTest(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "serialtest", "internal", "ccylaunch")
	got := staleSerialRows(t, dir, map[string]string{"TestSerial": "", "TestParallel": "", "TestGone": ""})
	if want := []string{"TestGone", "TestParallel"}; !slices.Equal(got, want) {
		t.Fatalf("stale rows %q, want %q", got, want)
	}
}

// An exemption whose test has gone, or now runs in parallel, is removed with it.
func TestEverySerialLauncherRowNamesASerialTest(t *testing.T) {
	dir := filepath.Join(reporoot.Dir(t), "internal", "ccylaunch")
	if stale := staleSerialRows(t, dir, serialLauncherTests); len(stale) > 0 {
		t.Fatalf("serialLauncherTests rows that exempt nothing: %q", stale)
	}
}
