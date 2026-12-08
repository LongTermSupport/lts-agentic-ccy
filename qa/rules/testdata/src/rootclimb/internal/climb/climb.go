// Package climb finds the checkout root by counting ".." elements, and by the fixed forms.
package climb

import (
	"os"
	"path"
	"path/filepath"

	"rootclimb/internal/modroot"
)

const up = ".."

// denySettings is a checkout file named by a climb from the package directory.
const denySettings = "../../../files/settings.json" // want `hand-counted climb`

// repoRoot is the defect: one level short once the package moved.
func repoRoot() (string, error) {
	return filepath.Abs(filepath.Join("..", "..", "..")) // want `hand-counted climb`
}

func readUnder(rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join("..", "..", "..", rel)) // want `hand-counted climb`
}

func viaConstant() string {
	return filepath.Join(up, up, "files") // want `hand-counted climb`
}

func slashPiece() string {
	return path.Join("../..", "files") // want `hand-counted climb`
}

func statLiteral() error {
	_, err := os.Stat("../../files") // want `hand-counted climb`
	return err
}

func readDeny() ([]byte, error) {
	return os.ReadFile(denySettings)
}

func sibling() string {
	return filepath.Join("..", "sibling")
}

func fromNamed(store string) string {
	return filepath.Join(store, "..", "..", "config")
}

func plantLink(lock string) error {
	return os.Symlink("../../../elsewhere", lock)
}

func message() string {
	return "a path such as ../../x is refused"
}

func fixed(wd string) (string, error) {
	root, err := modroot.Find(wd)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "files", "settings.json"), nil
}
