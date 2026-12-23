package seatstyle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func kitWithStyle(t *testing.T) string {
	t.Helper()
	kit := t.TempDir()
	style := filepath.Join(kit, "plugin", "teamchat", "output-styles", "seat.md")
	if err := os.MkdirAll(filepath.Dir(style), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(style, []byte("---\nname: seat\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return kit
}

func TestAKitHoldsTheStyleOnlyWithItsFile(t *testing.T) {
	for _, c := range []struct {
		kit  string
		want bool
	}{{kitWithStyle(t), true}, {t.TempDir(), false}} {
		got, err := InKit(c.kit)
		if err != nil || got != c.want {
			t.Errorf("InKit(%s) = %v, %v; want %v", c.kit, got, err, c.want)
		}
	}
}

// A kit that cannot be looked at is not a kit without the style.
func TestAKitThatCannotBeLookedAtIsAnError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "kit")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := InKit(file); err == nil {
		t.Fatalf("a kit that is a file: %v, no error", got)
	}
}

func TestSelectAddsTheStyleAndKeepsTheOtherSettings(t *testing.T) {
	out, err := Select([]byte(`{"permissions":{"deny":["X"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		OutputStyle string `json:"outputStyle"`
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.OutputStyle != paths.OutputStyleName || len(got.Permissions.Deny) != 1 || got.Permissions.Deny[0] != "X" {
		t.Fatalf("selected: %s", out)
	}
}

func TestSelectRefusesWhatIsNotASettingsObject(t *testing.T) {
	for _, bad := range []string{"", "[]", "null", "{"} {
		if out, err := Select([]byte(bad)); err == nil {
			t.Errorf("Select(%q) = %s, no error", bad, out)
		}
	}
}
