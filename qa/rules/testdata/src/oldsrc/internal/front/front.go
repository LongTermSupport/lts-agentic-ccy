// Package front names checkout files under the directory the Go code moved up out of, and by the
// fixed forms.
package front

import (
	"os"
	"path/filepath"
)

// frontRel is the defect: the file is at internal/ccylaunch/front.go now.
const frontRel = "src-go/internal/ccylaunch/front.go" // want `old src-go/ directory`

func readFront(root string) ([]byte, error) {
	return os.ReadFile(filepath.Join(root, frontRel))
}

func readUnder(root string) ([]byte, error) {
	return os.ReadFile(filepath.Join(root, "src-go/internal/screen/x.txt")) // want `old src-go/ directory`
}

func absolute() string {
	return "/src/src-go/go.mod" // want `old src-go/ directory`
}

func raw() string {
	return `see src-go/cmd/teamchat` // want `old src-go/ directory`
}

// A path built piece by piece is not one literal.
func pieces(root string) string {
	return filepath.Join(root, "src-go", "internal")
}

func message() string {
	return "a src-go directory of another repository"
}

func fixed(root string) string {
	return filepath.Join(root, "internal", "ccylaunch", "front.go")
}
