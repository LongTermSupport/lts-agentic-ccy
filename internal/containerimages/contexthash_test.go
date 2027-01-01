package containerimages

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/imagecontext"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestContextHashIsTheHashOfTheContextDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := rootfs.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	want, err := imagecontext.Hash(dir)
	if err != nil {
		t.Fatal(err)
	}

	w := newWorld(t)
	if code := w.run("context-hash", dir); code != term.ExitOK || w.out.String() != want+"\n" {
		t.Errorf("exit %d stdout %q stderr %q, want %s", code, w.out.String(), w.err.String(), want)
	}

	w = newWorld(t)
	if code := w.run("context-hash", filepath.Join(dir, "absent")); code != term.ExitFailure || w.out.Len() != 0 ||
		!strings.Contains(w.err.String(), "absent") {
		t.Errorf("no context: exit %d stdout %q stderr %q", code, w.out.String(), w.err.String())
	}
}
