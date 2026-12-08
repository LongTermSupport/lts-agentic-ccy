package qatrees

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// oldTable is where the monorepo kept the table; built so this file does not name it itself.
var oldTable = "scripts/qa-" + "trees.tsv"

// one-trees-reader (issue #217): the trees table has one parser, this package's. A second
// parser drifts from it, and a reader of the old path reads a file this repository lacks.
func TestTheTreesTableHasOneParserAndNoReaderOfTheOldPath(t *testing.T) {
	qa := filepath.Join(reporoot.Dir(t), "qa")
	parsers, err := rowParsers(qa)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"internal/qatrees/qatrees.go"}; !slices.Equal(parsers, want) {
		t.Errorf("one-trees-reader: the non-test files that parse rows of the trees table are %q, want only %q: read it through qatrees.Load", parsers, want)
	}
	naming, err := namingOldPath(qa)
	if err != nil {
		t.Fatal(err)
	}
	if len(naming) > 0 {
		t.Errorf("one-trees-reader: %q name %s, which this repository does not have: the table is %s", naming, oldTable, File)
	}
}

// The detector is red on the defect it names: a second parser, and a reader of the old path.
func TestTheDetectorFindsASecondParserAndTheOldPath(t *testing.T) {
	dir := t.TempDir()
	second := "package d\n\nfunc row(list string) int {\n\tswitch list {\n\tcase \"shell\":\n\t\treturn 1\n\tcase \"python\":\n\t\treturn 2\n\t}\n\treturn 0\n}\n"
	for rel, text := range map[string]string{
		"d/trees.go":      second,
		"d/trees_test.go": second,
		"d/path.go":       "package d\n\nconst f = " + strconv.Quote(oldTable) + "\n",
		"d/other.go":      "package d\n\nfunc kind(k string) bool {\n\tswitch k {\n\tcase \"shell\":\n\t\treturn true\n\t}\n\treturn false\n}\n",
	} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := rowParsers(dir); err != nil || !slices.Equal(got, []string{"d/trees.go"}) {
		t.Fatalf("parsers %q, %v", got, err)
	}
	if got, err := namingOldPath(dir); err != nil || !slices.Equal(got, []string{"d/path.go"}) {
		t.Fatalf("naming %q, %v", got, err)
	}
}

// goFiles is every .go file under dir, slash paths relative to it.
func goFiles(dir string) ([]string, error) {
	var rels []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	})
	return rels, err
}

// rowParsers are the non-test files with a switch that has both list names as cases: the shape
// of a parser of the table's rows.
func rowParsers(dir string) ([]string, error) {
	files, err := goFiles(dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, rel := range files {
		if strings.HasSuffix(rel, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if switchesOnBothLists(file) {
			found = append(found, rel)
		}
	}
	return found, nil
}

func switchesOnBothLists(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		sw, ok := n.(*ast.SwitchStmt)
		if !ok {
			return !found
		}
		cases := map[string]bool{}
		for _, stmt := range sw.Body.List {
			clause, isClause := stmt.(*ast.CaseClause)
			if !isClause {
				continue
			}
			for _, expr := range clause.List {
				if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if value, err := strconv.Unquote(lit.Value); err == nil {
						cases[value] = true
					}
				}
			}
		}
		found = found || (cases["shell"] && cases["python"])
		return !found
	})
	return found
}

// namingOldPath are the files, tests included, whose text names the old path.
func namingOldPath(dir string) ([]string, error) {
	files, err := goFiles(dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, rel := range files {
		text, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(text), oldTable) {
			found = append(found, rel)
		}
	}
	return found, nil
}
