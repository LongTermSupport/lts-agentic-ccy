package ccystart

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// The two answers Claude Code 2.1.337 records in the global config when the owner picks
// "Yes, turn on Code Mode" on its confirmation screen; with both set the screen is not shown.
const (
	acceptedKey     = "codeModeCaveatsAcceptedV1"
	autoAcceptedKey = "codeModeAutoModeCaveatAcceptedV1"
)

// codeModeTree is a start whose global config and user settings are in the fixture.
type codeModeTree struct {
	fixture
	config, settings string
}

func newCodeModeTree(t *testing.T) codeModeTree {
	t.Helper()
	f := newFixture(t)
	tree := codeModeTree{
		fixture:  f,
		config:   filepath.Join(f.dir, "home", ".claude.json"),
		settings: filepath.Join(f.dir, "home", ".claude", "settings.json"),
	}
	tree.paths.GlobalConfig, tree.paths.UserSettings = tree.config, tree.settings

	return tree
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := rootfs.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s is not JSON: %v\n%s", path, err, raw)
	}

	return out
}

func TestCodeModeOnRecordsTheAcceptanceAndKeepsTheRestOfTheConfig(t *testing.T) {
	tree := newCodeModeTree(t)
	writeFile(t, tree.config, `{"hasCompletedOnboarding": true, "projects": {"/workspace": {"hasTrustDialogAccepted": true}}}`)

	got := tree.goRun(t, with(envCodeMode, "1"), []string{"claude"})
	if got.code != 0 || got.argv == nil {
		t.Fatalf("the start did not run claude: %+v", got)
	}

	cfg := readJSON(t, tree.config)
	if cfg[acceptedKey] != true || cfg[autoAcceptedKey] != true {
		t.Errorf("the acceptance is not recorded: %v", cfg)
	}
	if cfg["hasCompletedOnboarding"] != true {
		t.Errorf("a key the config already held was lost: %v", cfg)
	}
	if projects, ok := cfg["projects"].(map[string]any); !ok || projects["/workspace"] == nil {
		t.Errorf("the projects the config already held were lost: %v", cfg)
	}
}

func TestCodeModeOnCreatesTheConfigWhenThereIsNone(t *testing.T) {
	tree := newCodeModeTree(t)

	if got := tree.goRun(t, with(envCodeMode, "1"), []string{"claude"}); got.code != 0 {
		t.Fatalf("the start failed: %+v", got)
	}

	cfg := readJSON(t, tree.config)
	if cfg[acceptedKey] != true || cfg[autoAcceptedKey] != true {
		t.Errorf("the acceptance is not recorded: %v", cfg)
	}
	if info, err := os.Stat(tree.config); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the config is %v, %v, want private (0600)", info, err)
	}
}

func TestCodeModeAcceptanceIsTheSameWhenRunTwice(t *testing.T) {
	tree := newCodeModeTree(t)

	for range 2 {
		if got := tree.goRun(t, with(envCodeMode, "1"), []string{"claude"}); got.code != 0 {
			t.Fatalf("the start failed: %+v", got)
		}
	}

	if cfg := readJSON(t, tree.config); len(cfg) != 2 || cfg[acceptedKey] != true || cfg[autoAcceptedKey] != true {
		t.Errorf("two starts left %v, want exactly the two acceptances", cfg)
	}
}

func TestCodeModeOffLeavesTheConfigAlone(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"unset": with(),
		"zero":  with(envCodeMode, "0"),
		"empty": with(envCodeMode, ""),
	} {
		t.Run(name, func(t *testing.T) {
			tree := newCodeModeTree(t)
			writeFile(t, tree.config, `{"hasCompletedOnboarding": true}`)

			if got := tree.goRun(t, env, []string{"claude"}); got.code != 0 {
				t.Fatalf("the start failed: %+v", got)
			}

			if cfg := readJSON(t, tree.config); cfg[acceptedKey] != nil || cfg[autoAcceptedKey] != nil {
				t.Errorf("Code Mode is off but the acceptance was recorded: %v", cfg)
			}
		})
	}
}

// Claude Code turns Code Mode on from an env block in the user's settings as it does from the
// shell, and a seat's settings are where its owner may have put it.
func TestCodeModeSetInTheUserSettingsCountsToo(t *testing.T) {
	tree := newCodeModeTree(t)
	writeFile(t, tree.settings, `{"env": {"CLAUDE_CODE_EXPERIMENTAL_CODE_MODE": "1"}}`)

	if got := tree.goRun(t, with(), []string{"claude"}); got.code != 0 {
		t.Fatalf("the start failed: %+v", got)
	}

	if cfg := readJSON(t, tree.config); cfg[acceptedKey] != true || cfg[autoAcceptedKey] != true {
		t.Errorf("the acceptance is not recorded: %v", cfg)
	}
}

func TestAnOffValueInTheShellBeatsTheUserSettings(t *testing.T) {
	tree := newCodeModeTree(t)
	writeFile(t, tree.settings, `{"env": {"CLAUDE_CODE_EXPERIMENTAL_CODE_MODE": "1"}}`)

	if got := tree.goRun(t, with(envCodeMode, "0"), []string{"claude"}); got.code != 0 {
		t.Fatalf("the start failed: %+v", got)
	}

	if _, err := os.Stat(tree.config); err == nil {
		t.Errorf("a shell that turns Code Mode off still had it accepted: %v", readJSON(t, tree.config))
	}
}

func TestSettingsThatAreNotJSONRefuseTheStartNamingTheFile(t *testing.T) {
	tree := newCodeModeTree(t)
	writeFile(t, tree.settings, `{not json`)

	got := tree.goRun(t, with(), []string{"claude"})
	if got.code == 0 || got.argv != nil || !strings.Contains(got.stderr, tree.settings) {
		t.Errorf("a start over unreadable settings: %+v, want a refusal naming %s", got, tree.settings)
	}
}

func TestAConfigThatCannotBeWrittenRefusesTheStartNamingTheFile(t *testing.T) {
	tree := newCodeModeTree(t)
	if err := os.MkdirAll(tree.config, 0o750); err != nil { // a directory where the file should be
		t.Fatal(err)
	}

	got := tree.goRun(t, with(envCodeMode, "1"), []string{"claude"})
	if got.code == 0 || got.argv != nil {
		t.Fatalf("the start went on with no acceptance recorded: %+v", got)
	}
	if !strings.Contains(got.stderr, tree.config) || !strings.Contains(got.stderr, "Code Mode") {
		t.Errorf("the refusal %q does not name the config and Code Mode", got.stderr)
	}
}
