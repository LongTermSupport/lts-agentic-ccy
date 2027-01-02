package ccystart

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const officialOn = `{"enabledPlugins":{"php-lsp@claude-plugins-official":true}}`

func phpHandedOver(f fixture, argv []string) bool {
	for _, dir := range pluginDirs(argv) {
		if filepath.Base(dir) == "phpantom-lsp" && strings.HasPrefix(dir, f.paths.ImageRoot) {
			return true
		}
	}
	return false
}

// An image built on the base stage ships no PHPantom and so no plugin for it.
func TestAnImageWithoutThePHPPluginStillStarts(t *testing.T) {
	f := withServers(t, "typescript-language-server")
	if err := os.RemoveAll(f.expand("{d}/image/plugins")); err != nil {
		t.Fatal(err)
	}
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || len(pluginDirs(got.argv)) != 1 {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
}

func TestTheOfficialPHPPluginTurnedOnReplacesPHPantom(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		php   bool
	}{
		{"nothing set", nil, true},
		{"in the user settings", map[string]string{"state/settings.json": officialOn}, false},
		{"in the project settings", map[string]string{"ws/.claude/settings.json": officialOn}, false},
		{"in the local settings", map[string]string{"ws/.claude/settings.local.json": officialOn}, false},
		{"turned off again locally", map[string]string{
			"ws/.claude/settings.json":       officialOn,
			"ws/.claude/settings.local.json": `{"enabledPlugins":{"php-lsp@claude-plugins-official":false}}`,
		}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := withServers(t, allServers...)
			for name, body := range c.files {
				writeFile(t, filepath.Join(f.dir, name), body)
			}
			got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
			if got.code != 0 || phpHandedOver(f, got.argv) != c.php {
				t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
			}
		})
	}
}

// Claude Code reports a settings file it cannot read itself, so the start goes on and says so.
func TestProjectSettingsThatAreNotJSONAreSaidAndTheSessionStarts(t *testing.T) {
	f := withServers(t, allServers...)
	writeFile(t, filepath.Join(f.dir, "ws/.claude/settings.json"), "{")
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || !phpHandedOver(f, got.argv) || !strings.Contains(got.stderr, "settings.json") {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
}

func TestAServerReachedThroughARelativePathEntryGetsNoPluginAndIsSaid(t *testing.T) {
	f := withServers(t, allServers...)
	f.relative = "pyright-langserver"
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || len(pluginDirs(got.argv)) != len(allServers)-1 {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
	if !strings.Contains(got.stderr, "pyright-langserver") || !strings.Contains(got.stderr, exec.ErrDot.Error()) {
		t.Errorf("stderr %q", got.stderr)
	}
}
