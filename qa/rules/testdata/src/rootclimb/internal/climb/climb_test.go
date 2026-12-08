package climb

import (
	"os"
	"path/filepath"
	"testing"
)

// A test file is judged: the climbs were all in tests.
func TestLauncher(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..")) // want `hand-counted climb`
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
}
