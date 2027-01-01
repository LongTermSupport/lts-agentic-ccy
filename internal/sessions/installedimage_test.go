package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

// Unless a test replaces it, the installed release's image is read from the build context the
// launcher builds from, which CCY_DOCKERFILE_DIR names.
func TestTheInstalledImageIsReadFromTheBuildContext(t *testing.T) {
	dir := t.TempDir()
	dockerfile := "FROM scratch\nLABEL claude-yolo-version=\"7.8.9\"\n"
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{Getenv: func(name string) string {
		if name == "CCY_DOCKERFILE_DIR" {
			return dir
		}

		return ""
	}}
	a.wireSeams()

	got, err := a.InstalledImage()
	if err != nil || got.Version != "7.8.9" || got.Hash == "" {
		t.Errorf("installed %+v, %v", got, err)
	}
}
