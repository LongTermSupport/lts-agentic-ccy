package releasemanifest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

func build(t *testing.T) Manifest {
	t.Helper()
	m, err := Build(modroot.Dir(t), "v9.8.7", "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Every released command is in the manifest: the release builds one asset for each directory
// under cmd/ and qa/cmd/ (release.yml).
func TestEveryReleasedCommandIsInTheManifest(t *testing.T) {
	m := build(t)
	var want, got []string
	for _, parent := range []string{"cmd", filepath.Join("qa", "cmd")} {
		entries, err := os.ReadDir(filepath.Join(modroot.Dir(t), parent))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() {
				want = append(want, e.Name())
			}
		}
	}
	for _, c := range m.Commands {
		got = append(got, c.Asset)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("commands %v, want %v", got, want)
	}
}

// A row for a command that no longer exists would name an asset no release holds.
func TestEveryInstallRowIsACommand(t *testing.T) {
	if m := build(t); len(m.Commands) != len(installs) {
		t.Fatalf("%d commands, %d rows", len(m.Commands), len(installs))
	}
}

// A name the bash libraries call is a name the manifest installs.
func TestEveryNameTheLibrariesCallIsInstalled(t *testing.T) {
	m := build(t)
	installed := map[string]bool{}
	for _, c := range m.Commands {
		installed[c.Name] = true
	}
	called := 0
	for _, lib := range append(slices.Clone(m.Libs), launcher) {
		text, err := os.ReadFile(filepath.Join(modroot.Dir(t), filepath.Clean(lib)))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range calledByUnderscore.FindAllString(string(text), -1) {
			called++
			if !installed[name] {
				t.Errorf("%s calls %s, which no command installs as", lib, name)
			}
		}
	}
	if called == 0 {
		t.Fatal("no _ccy- name found in the libraries: the check reads nothing")
	}
}

func TestManifestFields(t *testing.T) {
	m := build(t)
	if m.Schema != 1 || m.Version != "9.8.7" || m.Commit != "0123456789abcdef" {
		t.Errorf("schema %d, version %q, commit %q", m.Schema, m.Version, m.Commit)
	}
	for name, v := range map[string]string{"teamchat": m.Teamchat, "container": m.Container, "go": m.Go} {
		if v == "" || strings.ContainsAny(v, " \"") {
			t.Errorf("%s = %q", name, v)
		}
	}
	// The Go the image is built with, not the go line of go.mod: an installer checks its pin
	// against the Dockerfile's.
	dockerfile, err := os.ReadFile(filepath.Join(modroot.Dir(t), "files/var/local/claude-yolo/Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfile), "ARG GO_VERSION=\""+m.Go+"\"") {
		t.Errorf("go = %q is not the image's", m.Go)
	}
	if !slices.Contains(m.Libs, "files/var/local/claude-yolo/lib/common.bash") {
		t.Errorf("libs %v", m.Libs)
	}
}
