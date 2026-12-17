package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A key path is looked at three ways (issue 212): there, absent (nothing at it, or a plain file
// above it), and not lookable at all, which is an error and never "absent".
func TestRegularFileTellsThereFromAbsentFromUnlookable(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	loop := filepath.Join(dir, "loop")

	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		path    string
		want    bool
		wantErr bool
	}{
		{"a regular file", key, true, false},
		{"nothing at the path", filepath.Join(dir, "none"), false, false},
		{"a plain file above the path", filepath.Join(key, "below"), false, false},
		{"a directory", dir, false, false},
		{"a link that points at itself", loop, false, true},
	}

	for _, c := range cases {
		got, err := regularFile(c.path)
		if got != c.want || (err != nil) != c.wantErr {
			t.Errorf("%s: got %v, %v; want %v, error %v", c.name, got, err, c.want, c.wantErr)
		}
	}
}
