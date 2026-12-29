package ccylaunch

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The launcher's whole safety case rests on a rootless engine, and the engine is the authority on
// that (issue 135). Every launcher engine call goes through container_cmd, so the gate lives
// there: a verb that runs or changes anything reaches an engine only after its own report says
// rootless. These tests drive the real lib/common.bash against a fake engine that logs its argv
// and answers `info` as the case says.

const fakeEngine = `#!/bin/bash
printf '%s\n' "$*" >> "$FAKE_LOG"
if [ "$1" = info ]; then
    printf '%s\n' "$FAKE_INFO"
    exit "${FAKE_INFO_EXIT:-0}"
fi
`

const (
	podmanRootless = "true"
	podmanRootful  = "false"
	dockerRootless = "[name=seccomp,profile=builtin name=rootless]"
	dockerRootful  = "[name=seccomp,profile=builtin]"
)

type gateRun struct {
	engine   string
	info     string
	infoExit string
	env      []string
}

// gateResult is what one launcher process did over the fake engine.
type gateResult struct {
	calls  []string // every argv the engine saw
	codes  []string // container_cmd's exit code per verb
	stderr string
}

// gateCalls runs each verb, one container_cmd call each, in one launcher process over the fake
// engine.
func gateCalls(t *testing.T, run gateRun, verbs ...string) gateResult {
	t.Helper()

	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")

	if err := rootfs.WriteFile(filepath.Join(dir, run.engine), []byte(fakeEngine), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var script strings.Builder

	script.WriteString(`source "$1"` + "\n")

	for _, verb := range verbs {
		script.WriteString("container_cmd " + verb + " >/dev/null; echo \"rc=$?\"\n")
	}

	env := append([]string{
		"PATH=" + dir + ":/usr/bin:/bin",
		"FAKE_LOG=" + logPath,
		"FAKE_INFO=" + run.info,
		"CCY_CONTAINER_ENGINE=" + run.engine,
	}, run.env...)

	if run.infoExit != "" {
		env = append(env, "FAKE_INFO_EXIT="+run.infoExit)
	}

	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash",
		Args: []string{"-c", script.String(), "gate", filepath.Join(launcherDir(t), "lib", "common.bash")},
		Env:  env,
	})
	if err != nil {
		t.Fatalf("the gate script: %v\n%s", err, res.Stderr)
	}

	out := gateResult{stderr: string(res.Stderr)}

	for _, line := range strings.Split(strings.TrimSpace(string(res.Stdout)), "\n") {
		out.codes = append(out.codes, strings.TrimPrefix(line, "rc="))
	}

	logged, err := rootfs.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range strings.Split(strings.TrimSpace(string(logged)), "\n") {
		if line != "" {
			out.calls = append(out.calls, line)
		}
	}

	return out
}

// beyondInfo is every engine call that is not the posture question itself.
func (r gateResult) beyondInfo() []string {
	var out []string

	for _, call := range r.calls {
		if !strings.HasPrefix(call, "info ") {
			out = append(out, call)
		}
	}

	return out
}

// A verb that runs or changes anything.
var gatedVerbs = []string{
	"run --rm img", "build -t img .", "rm -f c", "stop c", "commit c img", "exec c true",
	"network connect n c", "network create n", "image rm img", "unshare cat f", "frobnicate",
}

func TestContainerCmdRefusesEveryGatedVerbOnARootfulEngine(t *testing.T) {
	t.Parallel()

	for _, engine := range []struct{ name, info string }{{"podman", podmanRootful}, {"docker", dockerRootful}} {
		for _, verb := range gatedVerbs {
			got := gateCalls(t, gateRun{engine: engine.name, info: engine.info}, verb)

			if got.codes[0] != "1" {
				t.Errorf("%s %q on a rootful engine returned %s, want 1", engine.name, verb, got.codes[0])
			}

			if reached := got.beyondInfo(); len(reached) != 0 {
				t.Errorf("%s %q reached a rootful engine as %v", engine.name, verb, reached)
			}

			if !strings.Contains(got.stderr, "ROOTFUL") {
				t.Errorf("%s %q: the refusal does not say why: %q", engine.name, verb, got.stderr)
			}
		}
	}
}

func TestContainerCmdRefusesEveryGatedVerbWhenTheEngineCannotBeRead(t *testing.T) {
	t.Parallel()

	got := gateCalls(t, gateRun{engine: "podman", info: "Error: no socket", infoExit: "125"}, "run --rm img", "build .")

	if got.codes[0] != "1" || got.codes[1] != "1" {
		t.Errorf("exit codes %v, want both 1", got.codes)
	}

	if reached := got.beyondInfo(); len(reached) != 0 {
		t.Errorf("an unreadable engine was handed %v", reached)
	}

	if !strings.Contains(got.stderr, "Could not determine") {
		t.Errorf("the refusal does not say the posture was unreadable: %q", got.stderr)
	}
}

func TestContainerCmdRefusesAnEngineThatIsNeitherPodmanNorDocker(t *testing.T) {
	t.Parallel()

	got := gateCalls(t, gateRun{engine: "nerdctl", info: "true"}, "run --rm img")

	if got.codes[0] != "1" || len(got.beyondInfo()) != 0 {
		t.Errorf("an engine ccy cannot interrogate was let through: %v %v", got.codes, got.calls)
	}
}

func TestContainerCmdLetsARootlessEngineRunAndAsksOnce(t *testing.T) {
	t.Parallel()

	for _, engine := range []struct{ name, info string }{{"podman", podmanRootless}, {"docker", dockerRootless}} {
		got := gateCalls(t, gateRun{engine: engine.name, info: engine.info}, "run --rm img", "build -t img .", "rm -f c")

		for _, code := range got.codes {
			if code != "0" {
				t.Errorf("%s: a rootless engine refused a verb: %v", engine.name, got.codes)
			}
		}

		if len(got.calls) != 4 || !strings.HasPrefix(got.calls[0], "info ") {
			t.Errorf("%s: want one info then the three verbs, saw %v", engine.name, got.calls)
		}
	}
}

func TestContainerCmdLeavesTheReadOnlyVerbsToAnyEngine(t *testing.T) {
	t.Parallel()

	reads := []string{"info --format x", "version", "ps -a", "inspect c", "stats --no-stream", "image inspect img", "container inspect c", "network ls", "network inspect n"}
	got := gateCalls(t, gateRun{engine: "podman", info: podmanRootful}, reads...)

	for _, code := range got.codes {
		if code != "0" {
			t.Fatalf("a read-only verb was refused on a rootful engine: %v", got.codes)
		}
	}

	if len(got.calls) != len(reads) {
		t.Errorf("the read-only verbs were not all passed through: %v", got.calls)
	}
}

// A shell variable, never exported: an environment that carried the answer into a launch would be
// a way round the check, and a child process asks the engine itself.
func TestContainerCmdDoesNotTrustAnAnswerFromTheEnvironment(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"CCY_ENGINE_ROOTLESS_VERIFIED", "CCY_ENGINE_ROOTLESS", "ENGINE_ROOTLESS_VERIFIED"} {
		got := gateCalls(t, gateRun{engine: "podman", info: podmanRootful, env: []string{name + "=podman"}}, "run --rm img")

		if got.codes[0] != "1" {
			t.Errorf("%s=podman in the environment let a run through: %v", name, got.calls)
		}
	}
}
