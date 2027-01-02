package ccystart

import (
	"encoding/json"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

var allServers = []string{"bash-language-server", "phpantom_lsp", "pyright-langserver", "tsc"}

const phpManifest = "image/plugins/phpantom-lsp/.claude-plugin/plugin.json"

// noServers is the PATH of a session with no language server.
func noServers(string) (string, error) { return "", exec.ErrNotFound }

// withServers is a fixture whose image ships the PHP plugin and has these language servers.
func withServers(t *testing.T, servers ...string) fixture {
	t.Helper()
	f := newFixture(t)
	writeFile(t, f.expand("{d}/"+phpManifest), `{"name":"phpantom-lsp","lspServers":{"phpantom":{"command":"phpantom_lsp"}}}`)
	f.servers = servers
	return f
}

// pluginDirs are the --plugin-dir values right after claude in argv.
func pluginDirs(argv []string) []string {
	at := slices.Index(argv, claudeCmd)
	if at < 0 {
		return nil
	}
	var dirs []string
	for i := at + 1; i+1 < len(argv) && argv[i] == "--plugin-dir"; i += 2 {
		dirs = append(dirs, argv[i+1])
	}
	return dirs
}

func TestClaudeIsHandedAPluginForEachLanguageServerTheImageHas(t *testing.T) {
	f := withServers(t, allServers...)
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude", "--x", "a prompt"})
	want := []string{
		filepath.Join(f.paths.LSPDir, "bash-lsp"),
		filepath.Join(f.paths.ImageRoot, "plugins/phpantom-lsp"),
		filepath.Join(f.paths.LSPDir, "pyright-lsp"),
		filepath.Join(f.paths.LSPDir, "typescript-lsp"),
	}
	if got.code != 0 || !slices.Equal(pluginDirs(got.argv), want) {
		t.Fatalf("got %d %q, want plugin dirs %q\n%s", got.code, got.argv, want, got.stderr)
	}
	if rest := got.argv[1+2*len(want):]; !slices.Equal(rest, []string{"--x", "a prompt"}) {
		t.Errorf("the session's own arguments became %q", rest)
	}
	for dir, command := range map[string]string{"bash-lsp": "bash-language-server", "pyright-lsp": "pyright-langserver", "typescript-lsp": "tsc"} {
		raw, err := rootfs.ReadFile(filepath.Join(f.paths.LSPDir, dir, pluginManifest))
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Name       string `json:"name"`
			LSPServers map[string]struct {
				Command    string            `json:"command"`
				Extensions map[string]string `json:"extensionToLanguage"`
			} `json:"lspServers"`
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if manifest.Name != dir || len(manifest.LSPServers) != 1 {
			t.Fatalf("%s: %s", dir, raw)
		}
		for _, server := range manifest.LSPServers {
			if server.Command != command || len(server.Extensions) == 0 {
				t.Errorf("%s runs %q for %v", dir, server.Command, server.Extensions)
			}
		}
	}
}

func TestOnlyTheServersAnImageHasGetAPlugin(t *testing.T) {
	f := withServers(t, "tsc")
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	want := []string{filepath.Join(f.paths.LSPDir, "typescript-lsp")}
	if got.code != 0 || !slices.Equal(pluginDirs(got.argv), want) {
		t.Fatalf("got %d %q, want plugin dirs %q\n%s", got.code, got.argv, want, got.stderr)
	}
}

func TestThePluginsGoToClaudeThroughTeamchatAndTheSupervisor(t *testing.T) {
	f := withServers(t, allServers...)
	got := f.goRun(t, v2(envWrapper, supArmed), []string{"claude", "--x"})
	if got.code != 0 || len(pluginDirs(got.argv)) != len(allServers) || got.argv[len(got.argv)-1] != "--x" {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
}

func TestACommandThatIsNotClaudeGetsNoPlugin(t *testing.T) {
	f := withServers(t, allServers...)
	got := f.goRun(t, with(envNoSup, "1"), []string{"bash", "-l"})
	if got.code != 0 || !slices.Equal(got.argv, []string{"bash", "-l"}) {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
}

// The TypeScript plugin runs the compiler's own server, which TypeScript has from major 7, so
// the image and every documented install hold it there.
func TestTypeScriptIsInstalledHeldToTheMajorThatHasItsOwnServer(t *testing.T) {
	unheld := regexp.MustCompile(`(?m)(npm install[^\n]*[ \t]|^#?[ \t]+)typescript([ \t\\]|$)`)
	for _, name := range []string{
		"files/var/local/claude-yolo/Dockerfile",
		"files/var/local/claude-yolo/Dockerfile.project-template",
		"files/opt/claude-yolo/docs/CUSTOM-DOCKERFILES.txt",
	} {
		text, err := rootfs.ReadFile(filepath.Join(modroot.Dir(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if found := unheld.FindString(string(text)); found != "" {
			t.Errorf("%s installs typescript with no major: %q", name, found)
		}
		if !strings.Contains(string(text), "typescript@7") {
			t.Errorf("%s does not install typescript@7", name)
		}
	}
}

// A language server never stops a session: a plugin that cannot be set up is named and left out.
func TestAPluginThatCannotBeSetUpIsSaidAndLeftOut(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*testing.T, fixture)
		says  []string
		left  int
	}{
		{"an image manifest that is not JSON", func(t *testing.T, f fixture) {
			t.Helper()
			writeFile(t, f.expand("{d}/"+phpManifest), "{")
		}, []string{"phpantom-lsp"}, len(allServers) - 1},
		{"nowhere to write", func(t *testing.T, f fixture) {
			t.Helper()
			writeFile(t, f.paths.LSPDir, "a file")
		}, []string{"bash-lsp", "pyright-lsp", "typescript-lsp"}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := withServers(t, allServers...)
			c.setup(t, f)
			got := f.goRun(t, with(envNoSup, "1"), []string{"claude", "--x"})
			if got.code != 0 || len(pluginDirs(got.argv)) != c.left || got.argv[len(got.argv)-1] != "--x" {
				t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
			}
			for _, name := range c.says {
				if !strings.Contains(got.stderr, name) {
					t.Errorf("stderr %q does not name %s", got.stderr, name)
				}
			}
		})
	}
}

func TestAPathThatCannotBeSearchedIsSaidAndTheSessionStarts(t *testing.T) {
	f := withServers(t, allServers...)
	f.unsearchable = "tsc"
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || len(pluginDirs(got.argv)) != len(allServers)-1 {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
	if !strings.Contains(got.stderr, "typescript-lsp") || !strings.Contains(got.stderr, fs.ErrPermission.Error()) {
		t.Errorf("stderr %q", got.stderr)
	}
}
