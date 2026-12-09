package difftest

import (
	"path/filepath"
	"testing"
)

// installFront is installBash's launcher directory (the checkout's bash launcher changed by
// edit, when not nil), and returns the front's path.
func installFront(t *testing.T, edit func(string) string) string {
	t.Helper()
	return filepath.Join(filepath.Dir(installBash(t, edit)), frontName)
}
