package testbound_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// declaration is the line of the file that declares the bound of that name.
func declaration(t *testing.T, path, name string) string {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(source)) {
		if strings.HasPrefix(line, "const "+name+" = ") {
			return line
		}
	}
	t.Fatalf("%s declares no %s", path, name)
	return ""
}

// Each bound of the two modules is one value; the root module's test holds their ranges.
func TestTheBoundsAreTheRootModulesBounds(t *testing.T) {
	t.Parallel()
	root := reporoot.Dir(t)
	for _, name := range []string{"Wait", "Build"} {
		want := declaration(t, filepath.Join(root, "internal", "testbound", "testbound.go"), name)
		if got := declaration(t, filepath.Join(root, "qa", "internal", "testbound", "testbound.go"), name); got != want {
			t.Errorf("qa/internal/testbound declares %q, internal/testbound %q", got, want)
		}
	}
}
