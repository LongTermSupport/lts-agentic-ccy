package releasemanifest

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkoutOf writes the files, named with slashes, under a new root.
func checkoutOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A checkout short of anything the manifest states, or stating one version two ways, stops the
// build and names what is wrong.
func TestBuildNamesWhatIsWrongWithACheckout(t *testing.T) {
	good := map[string]string{
		launcher:                  `REQUIRED_CONTAINER_VERSION="1.2.3"` + "\n",
		"go.mod":                  "require github.com/LongTermSupport/lts-agentic-teamchat v1.0.0\n",
		dockerfile:                "ARG TEAMCHAT_VERSION=\"v1.0.0\"\nLABEL claude-yolo-version=\"1.2.3\"\nARG GO_VERSION=\"1.26.1\"\n",
		launcherDir + "/lib/a":    "",
		"cmd/ccy-teams/main.go":   "",
		"qa/cmd/qa-bash-limits/a": "",
		"docs/a.md":               "a\n",
	}
	for _, c := range []struct {
		name   string
		change map[string]string // a file's text in place of the good one; "" takes the file away
		want   string
	}{
		{"nothing wrong", nil, ""},
		{"no launcher", map[string]string{launcher: ""}, "claude-yolo"},
		{"no version line", map[string]string{launcher: "true\n"}, "REQUIRED_CONTAINER_VERSION"},
		{"the image's label differs", map[string]string{launcher: `REQUIRED_CONTAINER_VERSION="9"` + "\n"}, "claude-yolo-version"},
		{"the image's teamchat differs", map[string]string{"go.mod": "require github.com/LongTermSupport/lts-agentic-teamchat v2.0.0\n"}, "TEAMCHAT_VERSION"},
		{"no libs", map[string]string{launcherDir + "/lib/a": ""}, "lib"},
		{"a command with no row", map[string]string{"cmd/nobody/main.go": "x"}, "cmd/nobody has no row"},
		{"no qa commands", map[string]string{"qa/cmd/qa-bash-limits/a": ""}, "qa/cmd"},
		{"a packed file with no row", map[string]string{"files/etc/new": "x"}, "files/etc/new has no row"},
		{"no docs", map[string]string{"docs/a.md": ""}, "docs"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := maps.Clone(good)
			for name, text := range c.change {
				files[name] = text
				if text == "" {
					delete(files, name)
				}
			}
			_, err := Build(checkoutOf(t, files), "v1.0.0", "abc")
			switch {
			case c.want == "" && err != nil:
				t.Fatal(err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("want %q, got %v", c.want, err)
			}
		})
	}
}
