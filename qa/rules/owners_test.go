package rules

import (
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// ownerRow is one package or tree the rules name, with where the rules hold it.
type ownerRow struct {
	where, path string
	isTree      bool
}

// ownerRows is every row of pkgs and of the allowance tables.
func ownerRows(t *testing.T) []ownerRow {
	t.Helper()
	v := reflect.ValueOf(pkgs)
	treeType := reflect.TypeFor[tree]()
	var rows []ownerRow
	for i := range v.NumField() {
		f, field := v.Field(i), v.Type().Field(i)
		if f.Kind() != reflect.String {
			t.Fatalf("pkgs.%s is a %s: every row of the table is one package path or one tree", field.Name, f.Type())
		}
		rows = append(rows, ownerRow{where: "pkgs." + field.Name, path: f.String(), isTree: f.Type() == treeType})
	}
	allowances := map[string][]allowance{"recordRemovers": recordRemovers, "seatTextAllowances": seatTextAllowances}
	for _, name := range slices.Sorted(maps.Keys(allowances)) {
		for i, a := range allowances[name] {
			rows = append(rows, ownerRow{where: name + "[" + strconv.Itoa(i) + "]", path: a.pkg})
		}
	}
	return rows
}

// unnamed is each row that matches none of the package paths, as the rules match it.
func unnamed(rows []ownerRow, built []string) []string {
	var out []string
	for _, r := range rows {
		named := slices.ContainsFunc(built, func(p string) bool {
			if r.isTree {
				return inTree(p, tree(r.path))
			}
			return ownedBy(p, r.path)
		})
		if !named {
			out = append(out, r.where+" = "+strconv.Quote(r.path))
		}
	}
	return out
}

// builtPackages is every package the rules run over (the root module and the QA module, their
// tests included) and every package those import.
func builtPackages(t *testing.T) []string {
	t.Helper()
	root := reporoot.Dir(t)
	seen := map[string]bool{}
	for _, dir := range []string{root, filepath.Join(root, "qa")} {
		cfg := &packages.Config{Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps, Dir: dir, Tests: true}
		loaded, err := packages.Load(cfg, "./...")
		if err != nil {
			t.Fatalf("loading the packages of %s: %v", dir, err)
		}
		if n := packages.PrintErrors(loaded); n > 0 {
			t.Fatalf("loading the packages of %s: %d errors", dir, n)
		}
		packages.Visit(loaded, nil, func(p *packages.Package) { seen[p.PkgPath] = true })
	}
	return slices.Sorted(maps.Keys(seen))
}

// A rule that names a package by a path nothing builds recognises nothing: the package moved
// (to the kit or teamchat module) and the rule went silent without failing.
func TestOwnersNameBuiltPackages(t *testing.T) {
	if missing := unnamed(ownerRows(t), builtPackages(t)); len(missing) > 0 {
		t.Fatalf("rows naming no package the checked modules build or import:\n  %s", strings.Join(missing, "\n  "))
	}
}

func TestUnnamedReportsOnlyTheRowsNamingNothing(t *testing.T) {
	rows := []ownerRow{
		{where: "suffix", path: "internal/declare"},
		{where: "full", path: "example.com/kit/term"},
		{where: "partElement", path: "kit/ter"},
		{where: "treeOnly", path: "internal/teams"},
		{where: "tree", path: "internal/teams", isTree: true},
		{where: "testVariant", path: "internal/screen"},
		{where: "gone", path: "internal/term"},
	}
	built := []string{
		"example.com/ccy/internal/declare",
		"example.com/kit/term",
		"example.com/ccy/internal/teams/board",
		"example.com/ccy/internal/screen [example.com/ccy/internal/screen.test]",
	}
	want := []string{`partElement = "kit/ter"`, `treeOnly = "internal/teams"`, `gone = "internal/term"`}
	if got := unnamed(rows, built); !slices.Equal(got, want) {
		t.Fatalf("unnamed = %q, want %q", got, want)
	}
}
