// Package qatrees binds the kit's table of the trees no QA gate opens to this repository's own
// file, qa/trees.tsv: the daemon-deployed files (the owner's decision, CLAUDE/QA.md
// "Daemon-deployed files are never gated here"), vendored and generated trees, and the semgrep
// fixtures. A gate that chooses its own files reads the table through here instead of carrying a
// second list, which would drift from it (issue #217). The parser is the kit's; this package
// holds only where this repository keeps the table.
package qatrees

import (
	"fmt"
	"io/fs"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/qatrees"
)

// File is the table, relative to the repository root.
const File = "qa/trees.tsv"

// Table is the two lists: Shell serves shell, YAML, JavaScript and Markdown, Python serves
// Python.
type Table = qatrees.Table

// Load reads the table from the repository tree fsys.
func Load(fsys fs.FS) (Table, error) {
	return qatrees.Load(fsys, File)
}

// LoadFile reads the table from the file at path, for a repository that keeps its list somewhere
// other than File.
func LoadFile(path string) (Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return Table{}, fmt.Errorf("cannot read the excluded trees: %w", err)
	}
	table, parseErr := qatrees.Parse(f, path)
	if closeErr := f.Close(); parseErr == nil && closeErr != nil {
		return Table{}, fmt.Errorf("cannot read the excluded trees: %w", closeErr)
	}
	return table, parseErr
}

// Excluded is whether the path lies inside one of dirs (a list of the table).
func Excluded(rel string, dirs []string) bool {
	return qatrees.Excluded(rel, dirs)
}
