package seatusage_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatusage"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

type command struct {
	env            map[string]string
	ccy            *fakeCcy
	stdout, stderr strings.Builder
}

func newCommand(t *testing.T) *command {
	t.Helper()

	return &command{env: map[string]string{"XDG_RUNTIME_DIR": t.TempDir()}, ccy: &fakeCcy{}}
}

func (c *command) run(t *testing.T, want int, args ...string) {
	t.Helper()
	c.stdout.Reset()
	c.stderr.Reset()

	got := seatusage.Main(context.Background(), seatusage.Deps{
		Lookup: func(name string) (string, bool) { v, ok := c.env[name]; return v, ok },
		Report: c.ccy.report, Now: fixedNow, Stdout: &c.stdout, Stderr: &c.stderr,
	}, args)
	if got != want {
		t.Fatalf("%v exited %d, want %d\nstdout: %s\nstderr: %s", args, got, want, c.stdout.String(), c.stderr.String())
	}
}

func TestHelpNamesTheTimerVerbsAndAnyOtherArgumentIsAUsageError(t *testing.T) {
	c := newCommand(t)

	for _, flag := range []string{"-h", "--help"} {
		c.run(t, 0, flag)

		if !strings.Contains(c.stdout.String(), "ccy-sessions usage-snapshot enable | disable | status") {
			t.Errorf("%s:\n%s", flag, c.stdout.String())
		}
	}

	for _, args := range [][]string{{"run"}, {"-h", "now"}} {
		c.run(t, 64, args...)
	}
}

func TestTheUnitsRunTheWriterOftenEnough(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")

	fake := &execx.Fake{}
	fake.On([]string{"systemctl"}, execx.Result{})

	if _, err := seatusage.Units(home, fake).Enable(context.Background()); err == nil {
		t.Fatal("units that would run nothing were written")
	}

	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}

	// The installer asks only that the binary is there.
	if err := os.WriteFile(filepath.Join(bin, "_ccy-session-usage-snapshot"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := seatusage.Units(home, fake).Enable(context.Background()); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"ccy-usage-snapshot.service": "ExecStart=%h/.local/bin/_ccy-session-usage-snapshot\n",
		// With the reader's 300 s cache the oldest figures a seat reads are under 10 minutes old.
		"ccy-usage-snapshot.timer": "OnUnitActiveSec=240s\n",
	} {
		text, err := fs.ReadFile(os.DirFS(filepath.Join(home, ".config", "systemd", "user")), name)
		if err != nil || !strings.Contains(string(text), want) {
			t.Errorf("%s lacks %q (%v):\n%s", name, want, err, text)
		}
	}
}

func TestRunNeedsTheRuntimeDirectory(t *testing.T) {
	c := newCommand(t)
	delete(c.env, "XDG_RUNTIME_DIR")
	c.run(t, 1)

	if !strings.Contains(c.stderr.String(), "XDG_RUNTIME_DIR") {
		t.Errorf("stderr: %s", c.stderr.String())
	}
}

func TestRunSaysWhatItCouldNotRead(t *testing.T) {
	c := newCommand(t)
	if _, err := seatusage.Prepare(c.env["XDG_RUNTIME_DIR"], work, "work", ""); err != nil {
		t.Fatal(err)
	}

	c.ccy.stdout = "nothing"
	c.run(t, 1)

	if !strings.Contains(c.stderr.String(), "no report") {
		t.Errorf("stderr: %s", c.stderr.String())
	}
}
