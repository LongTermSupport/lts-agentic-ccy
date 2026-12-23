package look

import (
	"os"
	"testing"
)

// A test plants the failures and may read a path as present; it is not judged.
func TestPresent(t *testing.T) {
	if _, err := os.Stat(t.TempDir()); err != nil {
		t.Fatal("not there")
	}
}
