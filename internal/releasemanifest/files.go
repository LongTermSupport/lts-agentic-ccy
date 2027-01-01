package releasemanifest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// File is one file of the release tarball: its path there, its digest and where it is installed,
// as a class and a name under that class's directory. A file of class none is not installed.
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Class  Class  `json:"class"`
	Name   string `json:"name"`
}

// Dir is an install directory the release owns whole: a file there that this release does not
// hold does not belong to the install. Every other install directory may hold other files.
type Dir struct {
	Class Class  `json:"class"`
	Name  string `json:"name"`
}

// ownedDirs is the directories owned whole: the launcher reads every file of its library.
func ownedDirs() []Dir { return []Dir{{Class: LauncherLib, Name: "lib"}} }

// ImageContext is the directory the host builds the container image from.
const ImageContext Class = "image-context"

const (
	ccDir    = "files/var/local/claude-code/"
	shareDir = "files/opt/claude-yolo/"
	// customDir is where the project Dockerfile templates are installed, under the image context.
	customDir = "custom-dockerfiles/"
)

// contextFiles are the files of the launcher's tree that belong to the image's build context. That
// tree holds host files too, so each is named.
var contextFiles = []string{
	"Dockerfile", "agent-browser-mode-required", "agent-browser-session-guard", "entrypoint.sh",
	"fzf-pin.yml", "managed-settings.json", "source-commit",
}

// place is where the packed file at path is installed.
func place(path string) (Class, string, error) {
	if path == "VERSION" || strings.HasPrefix(path, "docs/") {
		return None, path, nil
	}

	if name, ok := strings.CutPrefix(path, ccDir); ok {
		return CCLib, name, nil
	}

	if name, ok := strings.CutPrefix(path, shareDir); ok {
		return ImageContext, name, nil
	}

	if name, ok := strings.CutPrefix(path, launcherDir+"/"); ok {
		switch {
		// The Go program is installed as claude-yolo, and the bash launcher beside it.
		case name == "claude-yolo":
			return LauncherLib, name + ".bash", nil
		case strings.HasPrefix(name, "lib/"):
			return LauncherLib, name, nil
		case strings.HasPrefix(name, "Dockerfile."):
			return ImageContext, customDir + name, nil
		case slices.Contains(contextFiles, name),
			strings.HasPrefix(name, "plugins/"), strings.HasPrefix(name, "supervisor-plugins/"):
			return ImageContext, name, nil
		}
	}

	return "", "", fmt.Errorf("%s has no row in the release manifest's table of installed files", path)
}

// packedFiles is one row for each file the release packs: VERSION and the files and docs trees
// (release.yml). VERSION is written by the release, so a checkout need not hold it.
func packedFiles(checkout fs.FS) ([]File, error) {
	var all []File

	add := func(path string) error {
		class, name, err := place(path)
		if err != nil {
			return err
		}

		data, err := fs.ReadFile(checkout, path)
		if err != nil {
			return err
		}

		sum := sha256.Sum256(data)
		all = append(all, File{Path: path, SHA256: hex.EncodeToString(sum[:]), Class: class, Name: name})

		return nil
	}

	if _, err := fs.Stat(checkout, "VERSION"); err == nil {
		if err := add("VERSION"); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	for _, root := range []string{"docs", "files"} {
		err := fs.WalkDir(checkout, root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}

			return add(path)
		})
		if err != nil {
			return nil, err
		}
	}

	slices.SortFunc(all, func(a, b File) int { return strings.Compare(a.Path, b.Path) })

	return all, nil
}
