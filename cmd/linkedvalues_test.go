package cmd_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// A command that needs a value set only by a link flag (-ldflags -X) is released without it unless
// the release build links it (issue 214: ccc's RequiredVersion was never linked, so the released
// ccc would refuse every run). The class is judged here: every package-level string a main package
// documents as set with -X must be linked by .github/workflows/release.yml as main.<Name>=, on a
// line that is not a comment. The workflow itself checks the built ccc holds the value.
func TestEveryValueACommandTakesFromALinkFlagIsLinkedByTheRelease(t *testing.T) {
	root := modroot.Dir(t)

	workflow, err := os.ReadFile(filepath.Clean(filepath.Join(root, ".github", "workflows", "release.yml")))
	if err != nil {
		t.Fatal(err)
	}

	mains, err := filepath.Glob(filepath.Join(root, "cmd", "*", "*.go"))
	if err != nil {
		t.Fatal(err)
	}

	found := 0

	for _, file := range mains {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		for _, name := range linkedStrings(t, file) {
			found++

			if want := "main." + name + "="; !linksOnALiveLine(string(workflow), want) {
				t.Errorf("%s declares %s as set with -X, and release.yml never links %s: the released binary would carry it empty",
					relativeTo(root, file), name, want)
			}
		}
	}

	if found == 0 {
		t.Fatal("no command documents a value set with -X: this test has nothing to judge, so it has stopped looking")
	}
}

// linkedStrings are the package-level string variables of a main package file whose comment says a
// link flag sets them.
func linkedStrings(t *testing.T, file string) []string {
	t.Helper()

	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}

	if parsed.Name.Name != "main" {
		return nil
	}

	var names []string

	for _, decl := range parsed.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || !documentsLinkFlag(gen) {
			continue
		}

		for _, spec := range gen.Specs {
			names = append(names, unsetStringNames(spec)...)
		}
	}

	return names
}

// documentsLinkFlag is whether a var declaration's comment says a link flag sets it.
func documentsLinkFlag(gen *ast.GenDecl) bool {
	if gen.Tok != token.VAR || gen.Doc == nil {
		return false
	}

	doc := gen.Doc.Text()

	return strings.Contains(doc, "-X") || strings.Contains(doc, "ldflags")
}

// unsetStringNames are the names a var spec declares as strings with no value of their own.
func unsetStringNames(spec ast.Spec) []string {
	value, isValue := spec.(*ast.ValueSpec)
	if !isValue || len(value.Values) != 0 {
		return nil
	}

	ident, isIdent := value.Type.(*ast.Ident)
	if !isIdent || ident.Name != "string" {
		return nil
	}

	names := make([]string, 0, len(value.Names))
	for _, n := range value.Names {
		names = append(names, n.Name)
	}

	return names
}

// linksOnALiveLine is whether a line of the workflow that is not a comment holds the link.
func linksOnALiveLine(workflow, link string) bool {
	for _, line := range strings.Split(workflow, "\n") {
		if live := strings.TrimSpace(line); !strings.HasPrefix(live, "#") && strings.Contains(live, link) {
			return true
		}
	}

	return false
}

func relativeTo(root, file string) string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return file
	}

	return rel
}
