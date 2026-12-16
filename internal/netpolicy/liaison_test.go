package netpolicy

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

// workerOpts is the run options the launcher builds for a seat: the checkout mount, a key
// mount and the credentials passed by name.
func workerOpts(extra ...string) []string {
	return append([]string{
		"--network", "podman",
		"-v", "/home/x/project-B:/workspace:z",
		"-v", "/tmp/stage:/root/.ssh/ccy-keys:ro,Z",
		"-e", "SSH_AUTH_SOCK=/run/ccy/ssh-agent",
		"-e", "GH_TOKEN",
	}, extra...)
}

// A liaison seat's launch reaches the engine with its checkout read-only and without a
// credential, a key or an agent (issue 203).
func TestALiaisonLaunchReachesTheEngineWalled(t *testing.T) {
	w := newWorld(t)
	w.exit = 75
	w.run(75, launchArgs("podman", workerOpts("--label", seatwall.Label), "claude")...)
	create := w.call("podman create")
	text := strings.Join(create.Args, " ")
	for _, gone := range []string{"GH_TOKEN", "SSH_AUTH_SOCK", "/root/.ssh"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s reached the engine in a liaison launch: %s", gone, text)
		}
	}
	if !slices.Contains(create.Args, "/home/x/project-B:/workspace:z,ro") {
		t.Errorf("the checkout is not mounted read-only: %s", text)
	}
}

// A worker's launch is not changed by the wall.
func TestAWorkersLaunchKeepsItsCredentials(t *testing.T) {
	w := newWorld(t)
	w.exit = 75
	w.run(75, launchArgs("podman", workerOpts(), "claude")...)
	text := strings.Join(w.call("podman create").Args, " ")
	if !strings.Contains(text, "GH_TOKEN") || !strings.Contains(text, "/home/x/project-B:/workspace:z ") {
		t.Errorf("a worker's launch changed: %s", text)
	}
}

// A liaison launch the wall cannot make safe starts no container: nothing is created.
func TestALiaisonLaunchTheWallRefusesStartsNothing(t *testing.T) {
	w := newWorld(t)
	got := w.app(launchArgs("podman", workerOpts("--label", seatwall.Label, "--env-file", "/tmp/env"), "claude")...).Run(context.Background())
	if got == 0 {
		t.Fatal("a liaison launch with an env file was started")
	}
	if len(w.lines()) != 0 {
		t.Errorf("the engine was called for a refused liaison launch: %v", w.lines())
	}
	if !strings.Contains(w.stderr.String(), "--env-file") {
		t.Errorf("the refusal does not name the --env-file option: %s", w.stderr.String())
	}
}
