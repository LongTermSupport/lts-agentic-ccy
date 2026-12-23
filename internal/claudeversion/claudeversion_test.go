package claudeversion_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/claudeversion"
)

func written(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude-code-version")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWantedIsLatestWithoutAFile(t *testing.T) {
	got, err := claudeversion.Wanted(filepath.Join(t.TempDir(), "absent"))
	if err != nil || got != claudeversion.Latest {
		t.Fatalf("%q %v", got, err)
	}
}

func TestWantedReadsAnExactVersionOrLatest(t *testing.T) {
	for content, want := range map[string]string{
		"2.1.300\n": "2.1.300", "latest\n": claudeversion.Latest,
		"# pinned by the host\n\n2.1.300\n": "2.1.300", "2.1.300-beta.1": "2.1.300-beta.1",
	} {
		got, err := claudeversion.Wanted(written(t, content))
		if err != nil || got != want {
			t.Errorf("%q: %q %v", content, got, err)
		}
	}
}

// A file that names anything else stops the build: a range or a typo must not become "latest".
func TestWantedRefusesAnythingElse(t *testing.T) {
	for _, content := range []string{"", "# nothing\n", "^2.1.0\n", "2.1\n", "stable\n", "2.1.300\n2.1.301\n", "2.1.300 x\n"} {
		path := written(t, content)
		if got, err := claudeversion.Wanted(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%q: %q %v", content, got, err)
		}
	}
}

func TestWantedRefusesAFileItCannotRead(t *testing.T) {
	if _, err := claudeversion.Wanted(t.TempDir()); err == nil {
		t.Fatal("a directory is not read as no file")
	}
}

// latest is made exact before the build, so a cached layer cannot keep an older one.
func TestExactAsksTheRegistryForLatestOnly(t *testing.T) {
	asked := 0
	fetch := func() ([]byte, error) { asked++; return []byte(`{"name":"x","version":"2.1.301"}`), nil }
	got, err := claudeversion.Exact("2.1.300", fetch)
	if err != nil || got != "2.1.300" || asked != 0 {
		t.Fatalf("%q %v %d", got, err, asked)
	}
	got, err = claudeversion.Exact(claudeversion.Latest, fetch)
	if err != nil || got != "2.1.301" || asked != 1 {
		t.Fatalf("%q %v %d", got, err, asked)
	}
}

// No fallback: a registry that cannot be asked, or answers with no version, fails by name.
func TestExactFailsWithoutAnAnswer(t *testing.T) {
	down := errors.New("could not resolve host")
	if _, err := claudeversion.Exact(claudeversion.Latest, func() ([]byte, error) { return nil, down }); !errors.Is(err, down) {
		t.Fatalf("%v", err)
	}
	for _, body := range []string{"", "not json", `{}`, `{"version":"latest"}`} {
		got, err := claudeversion.Exact(claudeversion.Latest, func() ([]byte, error) { return []byte(body), nil })
		if err == nil {
			t.Errorf("%q: %q", body, got)
		}
	}
}
