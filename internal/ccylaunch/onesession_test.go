package ccylaunch

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/onesession"
)

// Issue 245: a project's settings env block is written over the container's environment, and
// only the managed settings outrank it.
func TestTheImagesManagedSettingsKeepOneClaudeProcess(t *testing.T) {
	t.Parallel()

	var managed struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(fileText(t, filepath.Join(launcherDir(t), managedSettingsFile))), &managed); err != nil {
		t.Fatal(err)
	}
	for _, pair := range onesession.Env() {
		name, want, found := strings.Cut(pair, "=")
		if !found || managed.Env[name] != want {
			t.Errorf("managed settings have %s=%q, want %q", name, managed.Env[name], want)
		}
	}
}
