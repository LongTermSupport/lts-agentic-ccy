package testbound_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// declaration is the line of the file that declares Wait.
func declaration(t *testing.T, path string) string {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(source)) {
		if strings.HasPrefix(line, "const Wait = ") {
			return line
		}
	}
	t.Fatalf("%s declares no Wait", path)
	return ""
}

// The two modules' bounds are one value; the root module's test holds its range.
func TestTheBoundIsTheRootModulesBound(t *testing.T) {
	t.Parallel()
	root := reporoot.Dir(t)
	want := declaration(t, filepath.Join(root, "internal", "testbound", "testbound.go"))
	if got := declaration(t, filepath.Join(root, "qa", "internal", "testbound", "testbound.go")); got != want {
		t.Fatalf("qa/internal/testbound declares %q, internal/testbound %q", got, want)
	}
}
