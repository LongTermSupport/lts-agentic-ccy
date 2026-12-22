package seatstyle

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The image's kit and the host's are the pinned teamchat release's plugin/ directory. Were the
// style somewhere else in it, every seat would start without the style.
func TestThePinnedTeamchatsKitHoldsTheStyle(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/LongTermSupport/lts-agentic-teamchat").Output()
	if err != nil {
		t.Fatalf("find the pinned teamchat: %v", err)
	}
	kit := filepath.Join(strings.TrimSpace(string(out)), "plugin")
	got, err := InKit(kit)
	if err != nil || !got {
		t.Fatalf("InKit(%s) = %v, %v; want the style there", kit, got, err)
	}
}
