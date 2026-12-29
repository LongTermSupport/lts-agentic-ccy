package ccylaunch

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const someID = "4f9c2b7d1e80a6c35d9f"

// unattendedRun is --list-unattended over one running TTY container, proj_yolo, with one process
// besides the shell that asks.
func unattendedRun(t *testing.T, process string, on func(r *run)) *run {
	t.Helper()
	return containersRun(t, func(r *run) {
		r.runner.On([]string{"podman", "ps"}, execx.Result{Stdout: []byte("proj_yolo\n")})
		r.runner.On([]string{"podman", "inspect"}, execx.Result{Stdout: []byte("true " + someID + "\n")})
		r.runner.On([]string{"ps"}, execx.Result{Stdout: []byte("  10 1 -bash\n  11 10 " + process + "\n")})
		on(r)
	}, listUnattendedFlag, "podman", "name=_yolo")
}

// Every spelling of a container's client keeps it off the list: one missed is a live session
// offered for stopping.
func TestAContainerWithAnyClientIsNotUnattended(t *testing.T) {
	t.Parallel()

	for _, client := range []string{
		"podman run -it --rm --name proj_yolo image claude",
		"/usr/bin/podman run -it --name=proj_yolo image",
		"podman start --attach --interactive proj_yolo",
		"podman start -ai proj_yolo",
		"podman container start -a proj_yolo",
		"podman attach proj_yolo",
		"podman container attach --detach-keys ctrl-p proj_yolo",
		"podman attach " + someID[:12],
		"_ccy-network-policy launch --name proj_yolo --image i -- podman run -it",
		"podman --remote attach proj_yolo",
		"podman --connection far start -a proj_yolo",
		"podman --log-level debug container attach proj_yolo",
		"podman-remote attach proj_yolo",
	} {
		r := unattendedRun(t, client, noRules)
		if code := r.start(t); code != term.ExitOK || r.stdout.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", client, code, r.stdout, r.stderr)
		}
	}
}

func TestATtyContainerWithNoClientIsUnattended(t *testing.T) {
	t.Parallel()

	for _, other := range []string{
		"podman attach proj_yolo_2",
		"podman run -it --name other_yolo image",
		"podman logs --follow proj_yolo",
		"vim podman attach proj_yolo",
		"podman run -it --name other_yolo image attach proj_yolo",
		"podman exec -it other_yolo attach proj_yolo -l",
	} {
		r := unattendedRun(t, other, noRules)
		if code := r.start(t); code != term.ExitOK || r.stdout.String() != "proj_yolo\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", other, code, r.stdout, r.stderr)
		}
	}
}

// --latest names whichever container was newest when the client started, which cannot be told
// afterwards, so nothing can be called unattended.
func TestAClientOfTheLatestContainerLeavesNothingListed(t *testing.T) {
	t.Parallel()

	for _, client := range []string{
		"podman attach --latest",
		"podman attach -l",
		"podman start -ail",
		"podman --remote start --attach --latest=true",
	} {
		r := unattendedRun(t, client, noRules)
		if code := r.start(t); code != term.ExitOK || r.stdout.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q", client, code, r.stdout)
		}
		if !strings.Contains(r.stderr.String(), "--latest") {
			t.Errorf("%s: stderr %q does not say why nothing is listed", client, r.stderr)
		}
	}
}

func TestAContainerWithoutATtyIsNeverUnattended(t *testing.T) {
	t.Parallel()

	r := unattendedRun(t, "vim", func(r *run) {
		r.runner.On([]string{"podman", "inspect"}, execx.Result{Stdout: []byte("false " + someID + "\n")})
	})
	if code := r.start(t); code != term.ExitOK || r.stdout.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
}

// A scan that could not look is a failure with its cause, never "none" and never a name.
func TestAScanThatCannotLookFails(t *testing.T) {
	t.Parallel()

	refused := execx.Result{ExitCode: 125, Stderr: []byte("Error: database is locked\n")}
	for what, on := range map[string]func(r *run){
		"the listing": func(r *run) { r.runner.On([]string{"podman", "ps"}, refused) },
		"the inspect of a container still listed": func(r *run) { r.runner.On([]string{"podman", "inspect"}, refused) },
		"the process table": func(r *run) {
			r.runner.OnFunc([]string{"ps"}, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, errors.New("database is locked") })
		},
	} {
		r := unattendedRun(t, "vim", on)
		said(t, r, term.ExitFailure, "database is locked")
		if r.stdout.Len() != 0 {
			t.Errorf("%s: stdout %q", what, r.stdout)
		}
	}
}

// A container that exits between the listing and its inspect is that race, and is skipped.
func TestAContainerThatExitedDuringTheScanIsSkipped(t *testing.T) {
	t.Parallel()

	r := unattendedRun(t, "vim", func(r *run) {
		r.runner.On([]string{"podman", "inspect"}, execx.Result{ExitCode: 125, Stderr: []byte("Error: no such container\n")})
		r.runner.On([]string{"podman", "ps", "--filter", "name=^proj_yolo$"}, execx.Result{})
	})
	if code := r.start(t); code != term.ExitOK || r.stdout.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, r.stdout, r.stderr)
	}
}
