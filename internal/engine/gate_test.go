package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylimits"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// E15 (issue 135): a call that runs or changes anything reaches the engine only after its own
// report has said rootless. These tests drive every such Engine method against engines that
// report rootful, cannot be read or are rootless.

func infoAnswer(kind Kind, rootless bool) execx.Result {
	switch {
	case kind == Podman && rootless:
		return execx.Result{Stdout: []byte("true\n")}
	case kind == Podman:
		return execx.Result{Stdout: []byte("false\n")}
	case rootless:
		return execx.Result{Stdout: []byte("[name=seccomp,profile=builtin name=rootless]\n")}
	default:
		return execx.Result{Stdout: []byte("[name=seccomp,profile=builtin]\n")}
	}
}

// answerPosture makes f's engines report rootless. A test that registers a catch-all rule for an
// engine calls it after, because a later rule wins.
func answerPosture(f *execx.Fake) {
	f.On([]string{"podman", "info", "--format", "{{.Host.Security.Rootless}}"}, infoAnswer(Podman, true))
	f.On([]string{"docker", "info", "--format", "{{.SecurityOptions}}"}, infoAnswer(Docker, true))
}

// refused is whether err is the refusal of an engine not known to be rootless.
func refused(err error) bool {
	var target *NotRootlessError

	return errors.As(err, &target)
}

// beyondPosture is what f ran but for the engine's posture questions.
func beyondPosture(f *execx.Fake) []execx.Cmd {
	var out []execx.Cmd
	for _, c := range f.Calls() {
		if len(c.Args) == 0 || c.Args[0] != "info" {
			out = append(out, c)
		}
	}

	return out
}

// gatedCalls is every Engine method that runs or changes something, each as a call to make.
func gatedCalls() map[string]func(e Engine) error {
	ctx := context.Background()
	lim := ccylimits.Limits{}
	secret := execx.Secret{}

	return map[string]func(e Engine) error{
		"ClaudeHelp": func(e Engine) error { _, err := e.ClaudeHelp(ctx, "img", lim); return err },
		"ClaudeVersion": func(e Engine) error {
			_, err := e.ClaudeVersion(ctx, "img", lim)
			return err
		},
		"RunWithSecret": func(e Engine) error {
			_, err := e.RunWithSecret(ctx, "img", lim, secret, "sh", "-c", "true")
			return err
		},
		"RunJob":          func(e Engine) error { _, err := e.RunJob(ctx, lim, Job{Image: "img"}); return err },
		"RequireRootless": func(e Engine) error { return e.RequireRootless(ctx) },
		"RunOnNetwork":    func(e Engine) error { _, err := e.RunOnNetwork(ctx, "net", "img", lim, "true"); return err },
		"Remove":          func(e Engine) error { return e.Remove(ctx, "c") },
		"Stop":            func(e Engine) error { return e.Stop(ctx, "c") },
		"RemoveNetwork":   func(e Engine) error { return e.RemoveNetwork(ctx, "n") },
		"UIDMap":          func(e Engine) error { _, err := e.UIDMap(ctx); return err },
	}
}

func callsBeyondInfo(f *execx.Fake) []string {
	var out []string

	for _, call := range beyondPosture(f) {
		out = append(out, call.Name+" "+strings.Join(call.Args, " "))
	}

	return out
}

func TestEveryGatedCallRefusesARootfulOrUnreadableEngine(t *testing.T) {
	for _, kind := range []Kind{Podman, Docker} {
		for name, call := range gatedCalls() {
			if kind == Docker && name == "UIDMap" {
				continue // docker has no uid map to read: it is refused before any engine call
			}

			for label, answer := range map[string]execx.Result{
				"rootful":    infoAnswer(kind, false),
				"unreadable": {ExitCode: 125, Stderr: []byte("Error: no socket")},
			} {
				e, f := engineOn(t, kind)
				f.On([]string{string(kind), "info"}, answer)

				err := call(e)

				if !refused(err) {
					t.Errorf("%s %s on a %s engine: error %v, want *NotRootlessError", kind, name, label, err)
				}

				if reached := callsBeyondInfo(f); len(reached) != 0 {
					t.Errorf("%s %s on a %s engine reached the engine as %v", kind, name, label, reached)
				}
			}
		}
	}
}

func TestEveryGatedCallRunsOnARootlessEngineAfterOneInfo(t *testing.T) {
	for _, kind := range []Kind{Podman, Docker} {
		e, f := engineOn(t, kind)
		f.On([]string{string(kind), "info"}, infoAnswer(kind, true))

		for name, call := range gatedCalls() {
			if refused(call(e)) {
				t.Errorf("%s %s was refused on a rootless engine", kind, name)
			}
		}

		infos := 0

		for _, call := range f.Calls() {
			if len(call.Args) > 0 && call.Args[0] == "info" {
				infos++
			}
		}

		if infos != 1 {
			t.Errorf("%s: the posture was asked %d times, want once for every copy of the engine", kind, infos)
		}
	}
}

func TestTheReadOnlyCallsNeedNoPosture(t *testing.T) {
	for _, args := range [][]string{
		{"info", "--format", "x"},
		{"version"},
		{"ps", "-a"},
		{"images"},
		{"inspect", "c"},
		{"stats"},
		{"image", "inspect", "i"},
		{"container", "inspect", "c"},
		{"network", "ls"},
		{"volume", "ls"},
		{"network", "inspect", "n"},
	} {
		if !readOnly(args) {
			t.Errorf("%v is gated, but cannot run or change anything", args)
		}
	}

	for _, args := range [][]string{
		nil,
		{"exec", "c", "true"},
		{"rm", "c"},
		{"stop", "c"},
		{"build", "."},
		{"network", "rm", "n"},
		{"network", "connect", "n", "c"},
		{"image", "rm", "i"},
		{"volume", "rm", "v"},
		{"unshare", "cat"},
		{"image"},
		{"frobnicate"},
	} {
		if readOnly(args) {
			t.Errorf("%v is let through ungated", args)
		}
	}
}
