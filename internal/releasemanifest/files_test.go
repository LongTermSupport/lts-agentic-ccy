package releasemanifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// Every file the release packs has a row that says what it holds.
func TestEveryPackedFileHasARowWithItsDigest(t *testing.T) {
	m := build(t)
	checkout := os.DirFS(modroot.Dir(t))

	var want, got []string

	for _, root := range []string{"files", "docs"} {
		err := fs.WalkDir(checkout, root, func(at string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				want = append(want, at)
			}

			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range m.Files {
		got = append(got, f.Path)

		data, err := fs.ReadFile(checkout, f.Path)
		if err != nil {
			t.Fatal(err)
		}

		sum := sha256.Sum256(data)
		if f.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: digest %s is not the file's", f.Path, f.SHA256)
		}
	}

	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Fatalf("files %v, want %v", got, want)
	}
}

func TestWhereAPackedFileIsInstalled(t *testing.T) {
	const launcherTree, ccTree = "files/var/local/claude-yolo/", "files/var/local/claude-code/"

	for path, want := range map[string]File{
		launcherTree + "claude-yolo":                 {Class: LauncherLib, Name: "claude-yolo.bash"},
		launcherTree + "lib/common.bash":             {Class: LauncherLib, Name: "lib/common.bash"},
		launcherTree + "Dockerfile":                  {Class: ImageContext, Name: "Dockerfile"},
		launcherTree + "source-commit":               {Class: ImageContext, Name: "source-commit"},
		launcherTree + "Dockerfile.project-template": {Class: ImageContext, Name: "custom-dockerfiles/Dockerfile.project-template"},
		launcherTree + "supervisor-plugins/x.py":     {Class: ImageContext, Name: "supervisor-plugins/x.py"},
		"files/opt/claude-yolo/skills/browsing/x.md": {Class: ImageContext, Name: "skills/browsing/x.md"},
		ccTree + "cc": {Class: CCLib, Name: "cc"},
		"docs/ccy.md": {Class: None, Name: "docs/ccy.md"},
		"VERSION":     {Class: None, Name: "VERSION"},
	} {
		class, name, err := place(path)
		if err != nil || class != want.Class || name != want.Name {
			t.Errorf("%s: %q %q %v, want %q %q", path, class, name, err, want.Class, want.Name)
		}
	}
}

// Two rows for one destination would have an installer write one over the other.
func TestNoTwoRowsAreInstalledToOnePlace(t *testing.T) {
	m := build(t)
	taken := map[Dir]string{}

	claim := func(at Dir, what string) {
		if at.Class == None {
			return
		}

		if other, ok := taken[at]; ok {
			t.Errorf("%s and %s are both installed as %s %s", other, what, at.Class, at.Name)
		}

		taken[at] = what
	}

	for _, c := range m.Commands {
		claim(Dir{c.Class, c.Name}, "the command "+c.Asset)
	}

	for _, f := range m.Files {
		claim(Dir{f.Class, f.Name}, f.Path)
	}
}

// The release writes these two before it packs the tarball; a checkout holds neither.
func TestTheFilesTheReleaseWritesHaveRows(t *testing.T) {
	const sourceCommit = "files/var/local/claude-yolo/source-commit"

	files, err := packedFiles(fstest.MapFS{
		"VERSION":    {Data: []byte("1.2.3\n")},
		sourceCommit: {Data: []byte("abc\n")},
		"docs/a.md":  {Data: []byte("a")},
	})
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, f := range files {
		got = append(got, f.Path)
	}

	if want := []string{"VERSION", "docs/a.md", sourceCommit}; !slices.Equal(got, want) {
		t.Fatalf("files %v, want %v", got, want)
	}
}

// An installer reads these keys by name.
func TestTheManifestKeys(t *testing.T) {
	data, err := json.Marshal(Manifest{Files: []File{{}}, Owned: []Dir{{}}})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"files":[{"path":"","sha256":"","class":"","name":""}]`,
		`"owned":[{"class":"","name":""}]`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %s in %s", want, data)
		}
	}
}

// A new file in a place the table does not cover stops the release rather than being guessed at.
func TestAPackedFileWithNoRowIsRefused(t *testing.T) {
	for _, path := range []string{"files/var/local/claude-yolo/new-file", "files/etc/new-file"} {
		checkout := fstest.MapFS{path: {Data: []byte("x")}, "docs/a.md": {Data: []byte("a")}}

		if _, err := packedFiles(checkout); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// A reader fails an extra file only in a directory the release owns whole: every other is shared.
func TestTheLibraryDirectoryIsOwnedWhole(t *testing.T) {
	m := build(t)
	if !slices.Equal(m.Owned, []Dir{{Class: LauncherLib, Name: "lib"}}) {
		t.Fatalf("owned %v", m.Owned)
	}

	if !slices.ContainsFunc(m.Files, func(f File) bool {
		return f.Class == m.Owned[0].Class && strings.HasPrefix(f.Name, m.Owned[0].Name+"/")
	}) {
		t.Fatal("no file is installed in the owned directory")
	}
}

// The manifest lists what the release workflow packs, so the two name the same trees.
func TestThePackedTreesAreTheWorkflowsOwn(t *testing.T) {
	workflow, err := os.ReadFile(filepath.Join(modroot.Dir(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(workflow), `-czf "dist/ccy-${TAG#v}.tar.gz" VERSION files docs`+"\n") {
		t.Fatal("release.yml packs something other than VERSION, files and docs")
	}
}
