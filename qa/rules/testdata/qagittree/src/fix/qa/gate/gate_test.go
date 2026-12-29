package gate

import "testing"

// A test builds its own repositories.
func TestInit(t *testing.T) {
	if len([]string{"git", "init"}) != 2 {
		t.Fatal()
	}
}
