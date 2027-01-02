package ccystart

import (
	"path/filepath"
	"testing"
)

// A start that cannot read or write the files Code Mode needs says so rather than going on.
func TestCodeModeFilesThatCannotBeUsedAreErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file")
	writeFile(t, file, "x")
	s := &start{Session: Session{Env: func(string) (string, bool) { return "", false }}}
	s.Paths.UserSettings, s.Paths.GlobalConfig = dir, dir
	if _, err := s.codeModeEnabled(); err == nil {
		t.Error("user settings that are a directory read as settings")
	}
	if err := s.acceptCodeMode(); err == nil {
		t.Error("a global config that is a directory was written")
	}
	if err := writeWhole(filepath.Join(file, "under-a-file"), nil); err == nil {
		t.Error("a file was written under a file")
	}
	if err := writeWhole(dir, nil); err == nil {
		t.Error("a directory was replaced by a file")
	}
}
