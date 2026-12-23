// Package shellglobs holds sgconfig.yml to the shell scripts ast-grep cannot recognise itself.
package shellglobs

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// namedForBash is the set of file names sgconfig.yml gives to ast-grep's bash parser.
func namedForBash(config []byte) (map[string]bool, error) {
	var parsed struct {
		LanguageGlobs struct {
			Bash []string `yaml:"bash"`
		} `yaml:"languageGlobs"`
	}
	if err := yaml.Unmarshal(config, &parsed); err != nil {
		return nil, fmt.Errorf("sgconfig.yml: %w", err)
	}
	named := map[string]bool{}
	for _, name := range parsed.LanguageGlobs.Bash {
		named[name] = true
	}
	return named, nil
}

func TestOnlyANameListedForBashCounts(t *testing.T) {
	named, err := namedForBash([]byte("languageGlobs:\n  python:\n    - cc\n  bash:\n    - ccy-claude\n"))
	if err != nil {
		t.Fatal(err)
	}
	if named["cc"] || !named["ccy-claude"] {
		t.Errorf("named for bash: %v, want only ccy-claude", named)
	}
}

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
	named, err := namedForBash(config)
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
		if !named[path.Base(file)] {
			t.Errorf("%s is a shell script ast-grep skips: name %q under languageGlobs.bash in sgconfig.yml",
				file, path.Base(file))
		}
	}
	if found == 0 {
		t.Fatal("found no extensionless shell script, so this test proves nothing")
	}
}
