package imagecontext_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/imagecontext"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const dockerfile = "FROM x\nCOPY one.txt /one\nCOPY --chown=a:b tree/ /tree/\n" +
	"COPY --from=builder /out /usr/bin/\n"

func context() map[string]string {
	return map[string]string{
		"Dockerfile": dockerfile, "one.txt": "1", "tree/a": "a", "tree/deep/b": "b", "source-commit": "c1",
	}
}

func hashOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()

	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := rootfs.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	hash, err := imagecontext.Hash(dir)
	if err != nil {
		t.Fatal(err)
	}

	return hash
}

func TestTheSourcesAreWhatTheDockerfileCopiesFromItsContext(t *testing.T) {
	got, err := imagecontext.Sources(dockerfile)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"one.txt", "tree/"}; !slices.Equal(got, want) {
		t.Errorf("sources %q, want %q", got, want)
	}
}

// The build follows a link it is told to copy, so what the link leads to is an input.
func TestAFollowedLinksContentIsPartOfTheHash(t *testing.T) {
	dir := contextWith(t, "COPY one /one", map[string]string{"store/target": "1"}, map[string]string{"one": "store/target"})
	before := hashOfDir(t, dir)

	writeIn(t, dir, "store/target", "2")

	if after := hashOfDir(t, dir); after == before {
		t.Errorf("the content behind the link changed and the hash did not: %s", after)
	}
}

func TestAFollowedLinkToADirectoryHashesWhatIsInIt(t *testing.T) {
	dir := contextWith(t, "COPY d /d", map[string]string{"store/file": "1"}, map[string]string{"d": "store"})
	before := hashOfDir(t, dir)

	writeIn(t, dir, "store/file", "2")

	if after := hashOfDir(t, dir); after == before {
		t.Errorf("the content behind the link changed and the hash did not: %s", after)
	}
}

// A link found below a copied directory is copied as a link, so its target's content is no input.
func TestALinkBelowACopiedDirectoryIsNotFollowed(t *testing.T) {
	dir := contextWith(t, "COPY d /d", map[string]string{"d/file": "1", "other": "1"}, map[string]string{"d/l": "../other"})
	before := hashOfDir(t, dir)

	writeIn(t, dir, "other", "2")

	if after := hashOfDir(t, dir); after != before {
		t.Errorf("a file the build does not read changed the hash: %s then %s", before, after)
	}
}

func TestAFollowedLinkThatLeavesTheContextIsRefused(t *testing.T) {
	outside := t.TempDir()
	writeIn(t, outside, "target", "1")
	target := filepath.Join(outside, "target")

	for name, linkFrom := range map[string]func(dir string) (string, error){
		"absolute": func(string) (string, error) { return target, nil },
		"relative": func(dir string) (string, error) { return filepath.Rel(dir, target) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := contextWith(t, "COPY one /one", nil, nil)

			link, err := linkFrom(dir)
			if err != nil {
				t.Fatal(err)
			}

			if err := os.Symlink(link, filepath.Join(dir, "one")); err != nil {
				t.Fatal(err)
			}

			if got, err := imagecontext.Hash(dir); err == nil {
				t.Errorf("hashed as %s", got)
			}
		})
	}
}

func writeIn(t *testing.T, dir, name, data string) {
	t.Helper()

	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// contextWith is a build context whose Dockerfile has one copy line, with these files and links.
func contextWith(t *testing.T, copyLine string, files, links map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	writeIn(t, dir, "Dockerfile", "FROM x\n"+copyLine+"\n")

	for name, data := range files {
		writeIn(t, dir, name, data)
	}

	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func hashOfDir(t *testing.T, dir string) string {
	t.Helper()

	got, err := imagecontext.Hash(dir)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func TestTheHashCoversEveryContextInput(t *testing.T) {
	base := hashOf(t, context())
	if len(base) != 16 || hashOf(t, context()) != base {
		t.Fatalf("hash %q is not 16 digits that repeat", base)
	}

	for name, change := range map[string]func(map[string]string){
		"the Dockerfile":           func(f map[string]string) { f["Dockerfile"] += "RUN true\n" },
		"a copied file":            func(f map[string]string) { f["one.txt"] = "2" },
		"a file of a copied tree":  func(f map[string]string) { f["tree/deep/b"] = "2" },
		"a file added to the tree": func(f map[string]string) { f["tree/new"] = "" },
		"a file removed from it":   func(f map[string]string) { delete(f, "tree/a") },
		"a file renamed in it": func(f map[string]string) {
			f["tree/z"] = f["tree/a"]
			delete(f, "tree/a")
		},
		// Each file's length is hashed, so bytes cannot move between two files unseen.
		"bytes moved between files": func(f map[string]string) { f["tree/a"], f["tree/deep/b"] = "ab", "" },
	} {
		files := maps.Clone(context())
		change(files)

		if hashOf(t, files) == base {
			t.Errorf("%s changed, and the hash did not", name)
		}
	}

	other := context()
	other["source-commit"] = "c2"

	if hashOf(t, other) != base {
		t.Error("a file the Dockerfile does not copy changed the hash")
	}
}

func TestTheInstalledImageIsTheContextsHashAndVersionLabel(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) {
		t.Helper()

		if err := rootfs.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("FROM x\nLABEL claude-yolo-version=\"1.2.3\"\n")

	hash, err := imagecontext.Hash(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := imagecontext.Installed(dir)
	if err != nil || got != (imagecontext.Image{Hash: hash, Version: "1.2.3"}) {
		t.Errorf("installed %+v, %v", got, err)
	}

	write("FROM x\n")

	if got, err := imagecontext.Installed(dir); err == nil {
		t.Errorf("no version label: %+v, want an error", got)
	}
}

func TestAContextThatCannotBeReadHasNoHash(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no Dockerfile":     {},
		"a missing source":  {"Dockerfile": "COPY absent /x\n"},
		"a form not read":   {"Dockerfile": "ADD x /x\n", "x": ""},
		"an escape setting": {"Dockerfile": "# escape=`\nFROM x\n"},
	} {
		dir := t.TempDir()

		for file, data := range files {
			if err := rootfs.WriteFile(filepath.Join(dir, file), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		if hash, err := imagecontext.Hash(dir); err == nil {
			t.Errorf("%s: hash %q, want an error", name, hash)
		}
	}
}
