package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// screenWatchHost is a failover host that also has the detector's binary installed and a teamchat
// that has the notice verb.
func screenWatchHost(t *testing.T) *harness {
	t.Helper()
	h := failoverHost(t)
	h.fake.On([]string{"teamchat", "help", "notice"}, execx.Result{})
	bin := filepath.Join(h.env["HOME"], ".local", "bin")

	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(bin, "_ccy-session-screen-watch"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	return h
}

func TestScreenWatchEnableInstallsTheServiceAndStartsIt(t *testing.T) {
	h := screenWatchHost(t)
	exitCodeIs(t, h.run("screen-watch", "enable"), 0, h)

	if h.stdout() != "screen-watch ENABLED (units written)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	if _, err := os.Stat(h.failoverUnit("ccy-session-screen-watch.service")); err != nil {
		t.Fatalf("the service is not installed: %v", err)
	}

	for _, want := range []string{
		"systemctl --user try-restart ccy-session-screen-watch.service",
		"systemctl --user enable --now ccy-session-screen-watch.service",
	} {
		if !h.fake.Called(want) {
			t.Fatalf("%q was not run: %v", want, h.fake.Calls())
		}
	}
}

func TestScreenWatchEnableRefusesWhenTeamchatHasNoNoticeVerb(t *testing.T) {
	h := screenWatchHost(t)
	h.fake.OnError([]string{"teamchat", "help", "notice"}, errors.New("exit 64"))
	exitCodeIs(t, h.run("screen-watch", "enable"), 1, h)

	if !strings.Contains(h.stderr(), "teamchat notice") {
		t.Fatalf("stderr %q does not name the verb it needs", h.stderr())
	}

	if _, err := os.Stat(h.failoverUnit("ccy-session-screen-watch.service")); err == nil {
		t.Fatal("a unit was written for a host that cannot send its notices")
	}

	if h.fake.Called("systemctl --user enable --now ccy-session-screen-watch.service") {
		t.Fatal("the service was started on a host that cannot send its notices")
	}
}

func TestScreenWatchEnableRefusesWhenTheBinaryIsNotInstalled(t *testing.T) {
	h := failoverHost(t)
	h.fake.On([]string{"teamchat", "help", "notice"}, execx.Result{})
	exitCodeIs(t, h.run("screen-watch", "enable"), 1, h)

	if !strings.Contains(h.stderr(), "ccy-session-screen-watch") {
		t.Fatalf("stderr %q does not name the missing binary", h.stderr())
	}

	if _, err := os.Stat(h.failoverUnit("ccy-session-screen-watch.service")); err == nil {
		t.Fatal("a unit was written for a binary that is not there")
	}
}

func TestScreenWatchDisableRemovesTheServiceAndAnythingElseIsAUsageError(t *testing.T) {
	h := screenWatchHost(t)
	exitCodeIs(t, h.run("screen-watch", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("screen-watch", "disable"), 0, h)

	if h.stdout() != "screen-watch DISABLED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	exitCodeIs(t, h.run("screen-watch", "restart"), 64, h)
}
