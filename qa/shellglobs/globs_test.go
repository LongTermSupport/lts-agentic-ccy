// Package shellglobs holds sgconfig.yml to the shell scripts ast-grep cannot recognise itself.
package shellglobs

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// ast-grep picks a language by extension. A script without one that sgconfig.yml does not name is
// skipped by every bash rule, with nothing said.
func TestEveryExtensionlessShellScriptIsNamedForAstGrep(t *testing.T) {
	root := reporoot.Dir(t)
	listed, err := bashlimits.OSGit{}.Run(context.Background(), root,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard", "files", "scripts")
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(root, "sgconfig.yml"))
	if err != nil {
		t.Fatal(err)
	}
	tree := os.DirFS(root)
	found := 0
	for _, file := range strings.Split(strings.TrimRight(listed, "\x00"), "\x00") {
		if path.Ext(file) != "" {
			continue
		}
		shell, err := bashlimits.IsCandidate(tree, file)
		if err != nil {
			t.Fatal(err)
		}
		if !shell {
			continue
		}
		found++
		if !strings.Contains(string(config), "\n    - "+path.Base(file)+"\n") {
			t.Errorf("%s is a shell script ast-grep skips: name %q under languageGlobs in sgconfig.yml",
				file, path.Base(file))
		}
	}
	if found == 0 {
		t.Fatal("found no extensionless shell script, so this test proves nothing")
	}
}
