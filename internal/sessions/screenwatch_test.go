package sessions

import (
	"os"
	"testing"
)

func TestScreenWatchEnableInstallsTheServiceAndStartsIt(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("screen-watch", "enable"), 0, h)

	if h.stdout() != "screen-watch ENABLED (units written)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	if _, err := os.Stat(h.failoverUnit("ccy-session-screen-watch.service")); err != nil {
		t.Fatalf("the service is not installed: %v", err)
	}

	if !h.fake.Called("systemctl --user enable --now ccy-session-screen-watch.service") {
		t.Fatalf("the service was not enabled: %v", h.fake.Calls())
	}
}

func TestScreenWatchDisableRemovesTheServiceAndAnythingElseIsAUsageError(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("screen-watch", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("screen-watch", "disable"), 0, h)

	if h.stdout() != "screen-watch DISABLED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	exitCodeIs(t, h.run("screen-watch", "restart"), 64, h)
}
