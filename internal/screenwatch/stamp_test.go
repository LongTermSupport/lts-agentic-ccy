package screenwatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStampWritesTheTimeOfTheLastCycleAtomically(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "watch")
	path := filepath.Join(dir, "heartbeat")
	s := FileStamp{Path: path}
	if err := s.Stamp(at(0)); err != nil {
		t.Fatal(err)
	}
	if err := s.Stamp(at(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil || strings.TrimSpace(string(got)) != "2026-12-14T12:00:20Z" {
		t.Fatalf("heartbeat %q, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory holds %d entries (%v), want the heartbeat alone", len(entries), err)
	}
}

func TestAgeSaysHowOldTheLastCycleIsAndAMissingHeartbeatIsAnError(t *testing.T) {
	s := FileStamp{Path: filepath.Join(t.TempDir(), "heartbeat")}
	if _, err := s.Age(at(0)); err == nil {
		t.Fatal("a missing heartbeat must be an error: the detector never ran")
	}
	if err := s.Stamp(at(0)); err != nil {
		t.Fatal(err)
	}
	age, err := s.Age(at(90 * time.Second))
	if err != nil || age != 90*time.Second {
		t.Fatalf("age %v, %v", age, err)
	}
}

func TestAnUnreadableHeartbeatIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heartbeat")
	if err := os.WriteFile(path, []byte("not a time\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (FileStamp{Path: path}).Age(at(0)); err == nil {
		t.Fatal("garbage read as a time")
	}
}

func TestAStampThatCannotBeWrittenIsAnError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (FileStamp{Path: filepath.Join(blocker, "heartbeat")}).Stamp(at(0)); err == nil {
		t.Fatal("writing under a file succeeded")
	}
}
