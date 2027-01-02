package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccystart"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestRunStartsTheSessionInTheImagePaths(t *testing.T) {
	fake := &execx.Fake{}
	s := session([]string{"claude", "--x"})
	if s.Paths != ccystart.ImagePaths() {
		t.Fatalf("paths %+v", s.Paths)
	}
	// The image's own settings and config are not this test's to read: Code Mode is off in an
	// empty directory.
	s.Paths.GlobalConfig = filepath.Join(t.TempDir(), ".claude.json")
	s.Paths.UserSettings = filepath.Join(t.TempDir(), "settings.json")
	// A start writes into the state directory, so neither it nor the image may be the real one.
	s.Paths.ImageRoot, s.Paths.StateDir = t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(s.Paths.ImageRoot, "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.Paths.ImageRoot, "plugins/phpantom-lsp/.claude-plugin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := rootfs.WriteFile(filepath.Join(s.Paths.ImageRoot, "plugins/phpantom-lsp/.claude-plugin/plugin.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Env = func(k string) (string, bool) {
		v, ok := map[string]string{"PINGBUS_MEMBERSHIP": "off", "CCY_NO_SUPERVISOR": "1"}[k]
		return v, ok
	}
	s.Execer = fake
	if s.LookPath == nil {
		t.Fatal("the session cannot look for a language server")
	}
	// The host's own language servers are not the image's.
	s.Paths.LSPDir = t.TempDir()
	s.LookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	if code := run(s); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if execs := fake.Execs(); len(execs) != 1 || execs[0].Line() != "claude --x" {
		t.Fatalf("execs %v", execs)
	}
}
