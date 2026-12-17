package tokenfailover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A path that cannot be looked at is not a path that is absent (issue 212): a link that points at
// itself fails the look with a loop, and the answer is that error naming the path.

func TestAnAlertMarkThatCannotBeLookedAtIsAnErrorNotNoAlert(t *testing.T) {
	s := state{dir: t.TempDir()}
	mark := s.path("alerted", "session-A")

	if err := os.MkdirAll(filepath.Dir(mark), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Base(mark), mark); err != nil {
		t.Fatal(err)
	}

	sent, err := s.alerted("session-A")
	if err == nil || sent || !strings.Contains(err.Error(), mark) {
		t.Fatalf("want an error naming %s and no alert sent, got sent=%v err=%v", mark, sent, err)
	}
}

func TestAnAlertMarkThatIsAbsentIsNoAlert(t *testing.T) {
	s := state{dir: t.TempDir()}

	sent, err := s.alerted("session-A")
	if err != nil || sent {
		t.Fatalf("an absent mark is no alert and no error, got sent=%v err=%v", sent, err)
	}
}

func TestADaemonDirectoryThatCannotBeLookedAtIsAnErrorNamingIt(t *testing.T) {
	project := t.TempDir()
	loop := filepath.Join(project, "untracked")

	if err := os.Symlink("untracked", loop); err != nil {
		t.Fatal(err)
	}

	_, found, err := daemonDir(project)
	if err == nil || found || !strings.Contains(err.Error(), loop) {
		t.Fatalf("want an error naming %s, got found=%v err=%v", loop, found, err)
	}
}

func TestAProjectWithNoDaemonDirectoryHasNone(t *testing.T) {
	_, found, err := daemonDir(t.TempDir())
	if err != nil || found {
		t.Fatalf("an absent directory is none and no error, got found=%v err=%v", found, err)
	}
}
