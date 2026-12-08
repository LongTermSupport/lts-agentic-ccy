package front

import "testing"

// A test file is judged: the defect was in a test.
func TestFront(t *testing.T) {
	if readFront == nil {
		t.Fatal("src-go/internal/ccylaunch/front.go") // want `old src-go/ directory`
	}
}
