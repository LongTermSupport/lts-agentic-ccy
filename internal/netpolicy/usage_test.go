package netpolicy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func usageView(w *world) string { return filepath.Join(w.runtime, "ccy", "usage", name, "view") }

func wantUsageMount(t *testing.T, w *world, call string) {
	t.Helper()
	args := w.call(call).Args
	mount := usageView(w) + ":/run/ccy/usage:ro,z"
	if i := slices.Index(args, mount); i < 1 || args[i-1] != "-v" || i > slices.Index(args, image) {
		t.Errorf("no usage mount before the image in %v", args)
	}
}

// Both ways a session is started get the mount: held under the policy, and run without one.
func TestLaunchMountsTheSeatsUsageViewAndRemovesItAfter(t *testing.T) {
	for call, off := range map[string]bool{"podman create": false, "FG podman run": true} {
		w := newWorld(t)
		if off {
			w.write(HostFile(w.home, w.dir), "CCY_NETWORK_ALLOW=off\n")
		}
		w.run(0, launchArgs("podman", []string{"--network", "podman", "--label", "ccy-token=work"}, "claude")...)
		wantUsageMount(t, w, call)
		if _, err := os.Stat(filepath.Dir(usageView(w))); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the seat's directory outlived it: %v", call, err)
		}
	}
}

// A run with no token label is not a seat's session (ccy --ci), and gets no mount.
func TestLaunchWithoutATokenLabelMountsNoUsageView(t *testing.T) {
	w := newWorld(t)
	w.run(0, launchArgs("podman", []string{"--network", "podman"}, "claude")...)
	if args := strings.Join(w.call("podman create").Args, " "); strings.Contains(args, "/run/ccy/usage") {
		t.Errorf("mounted: %s", args)
	}
}

func TestLaunchRefusesWhenTheUsageDirectoryCannotBeMade(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(filepath.Join(w.runtime, "ccy"), 0o700); err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join(w.runtime, "ccy", "usage"), "in the way\n")
	w.run(term.ExitFailure, launchArgs("podman", []string{"--network", "podman", "--label", "ccy-token=work"}, "claude")...)
	if w.fake.Called("podman create") || !strings.Contains(w.stderr.String(), "usage directory") {
		t.Errorf("%v\n%s", w.lines(), w.stderr.String())
	}
}

// The client can end while its container runs on (detach keys, a killed client), and the seat
// still reads its file then: the directory goes only with the container.
func TestTheSeatsUsageDirectoryGoesOnlyWithItsContainer(t *testing.T) {
	for what, c := range map[string]struct {
		listed string
		err    error
		kept   bool
		said   string
	}{
		"gone":            {},
		"still there":     {listed: "0123abcd\n", kept: true},
		"cannot be asked": {err: errors.New("database is locked"), kept: true, said: "database is locked"},
	} {
		w := newWorld(t)
		w.fake.OnFunc([]string{"podman", "ps", "--all", "--quiet"}, func(execx.Cmd) (execx.Result, error) {
			return execx.Result{Stdout: []byte(c.listed)}, c.err
		})
		w.run(0, launchArgs("podman", []string{"--network", "podman", "--label", "ccy-token=work"}, "claude")...)
		// An exited container is still listed until --rm has removed it, so only a running or
		// paused one keeps the directory.
		asked := strings.Join(w.call("podman ps --all --quiet").Args, " ")
		if want := "--filter name=^" + name + "$ --filter status=running --filter status=paused"; !strings.HasSuffix(asked, want) {
			t.Errorf("%s: asked %s", what, asked)
		}
		_, err := os.Stat(usageView(w))
		if kept := err == nil; kept != c.kept {
			t.Errorf("%s: kept %v, want %v (%v)", what, kept, c.kept, err)
		}
		if !strings.Contains(w.stderr.String(), c.said) {
			t.Errorf("%s: stderr %s", what, w.stderr.String())
		}
	}
}
