package ccystart

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

var allServers = []string{"bash-language-server", "phpantom_lsp", "pyright-langserver", "typescript-language-server"}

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
	for dir, command := range map[string]string{"bash-lsp": "bash-language-server", "pyright-lsp": "pyright-langserver", "typescript-lsp": "typescript-language-server"} {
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
	f := withServers(t, "typescript-language-server")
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

func TestAPluginThatCannotBeSetUpRefusesTheStart(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*testing.T, fixture)
		says  string
	}{
		{"an unreadable image manifest", func(t *testing.T, f fixture) {
			t.Helper()
			removeAll(t, f.expand("{d}/"+phpManifest))
			if err := os.Mkdir(f.expand("{d}/"+phpManifest), 0o750); err != nil {
				t.Fatal(err)
			}
		}, "phpantom-lsp"},
		{"nowhere to write", func(t *testing.T, f fixture) {
			t.Helper()
			writeFile(t, f.paths.LSPDir, "a file")
		}, "bash-lsp"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := withServers(t, allServers...)
			c.setup(t, f)
			got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
			if got.code != int(term.ExitFailure) || got.argv != nil || !strings.Contains(got.stderr, c.says) {
				t.Fatalf("not refused: %+v", got)
			}
		})
	}
}

func TestAPathThatCannotBeSearchedRefusesTheStart(t *testing.T) {
	f := withServers(t)
	s := &start{Session: Session{LookPath: func(string) (string, error) { return "", fs.ErrPermission }}}
	s.Paths = f.paths
	if _, err := s.languageServerPlugins(); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("got %v", err)
	}
}

func TestABrokenLanguageServerManifestRefusesTheStart(t *testing.T) {
	f := withServers(t, allServers...)
	writeFile(t, f.expand("{d}/"+phpManifest), "{")
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != int(term.ExitFailure) || got.argv != nil || !strings.Contains(got.stderr, "phpantom-lsp") {
		t.Fatalf("not refused: %+v", got)
	}
}
