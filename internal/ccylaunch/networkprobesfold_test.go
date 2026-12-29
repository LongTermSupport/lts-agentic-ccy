package ccylaunch

// Ports scripts/test-ccy-network-version-probes.bash of fedora-desktop: the launcher's network
// check and its Claude Code version probes (B3 and B5 of the command-failure-dropped report). Both
// are asked of the real Go front (`--check-network`, `--claude-versions`), built here, through a
// fake podman and curl on PATH; the launcher's own code is cut out of it and run as it runs.
//
// The network check once read any failed `alpine wget` run as "no internet access", an engine or
// pull fault included, and the version probes dropped the cause they had captured and said
// "offline?". Each now says what failed, and the launcher acts on which.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// A `--version` run answers as FAKE_IMAGE_*, a `--network` run (the wget probe) as FAKE_NET_*.
const probeFakePodman = `#!/usr/bin/env bash
case " $* " in
" info --format {{.Host.Security.Rootless}} ") echo true; exit 0 ;;
*" --version "*) printf '%s' "${FAKE_IMAGE_OUT:-}"; printf '%s' "${FAKE_IMAGE_ERR:-}" >&2; exit "${FAKE_IMAGE_EXIT:-0}" ;;
*" --network "*) printf '%s' "${FAKE_NET_ERR:-}" >&2; exit "${FAKE_NET_EXIT:-0}" ;;
esac
echo "fake podman: unscripted: $*" >&2
exit 99
`

// The fake curl is the registry.
const probeFakeCurl = `#!/usr/bin/env bash
printf '%s' "${FAKE_REG_OUT:-}"; printf '%s' "${FAKE_REG_ERR:-}" >&2; exit "${FAKE_REG_EXIT:-0}"
`

const probeUpdateRun = `source "$LIB_DIR/common.bash" || exit 90
source "$PROBE_BLOCK" || exit 91
SCRIPT_DIR="$SCRATCH" CONTAINER_ENGINE=podman VERSION_CHECK_CACHE="$SCRATCH/cache"
auto_update_claude_code claude-yolo:latest
`

const probeNetworkRun = `source "$LIB_DIR/common.bash" || exit 90
SCRIPT_DIR="$SCRATCH" CONTAINER_ENGINE=podman SELECTED_NETWORK=appnet
cd "$SCRATCH/project" || exit 91
source "$PROBE_BLOCK"
`

type npProbeWorld struct {
	t       *testing.T
	root    string
	bin     string
	update  string
	network string
}

func npNewProbeWorld(t *testing.T) *npProbeWorld {
	t.Helper()

	root := t.TempDir()
	w := &npProbeWorld{t: t, root: root, bin: filepath.Join(root, "bin"), update: filepath.Join(root, "update.bash"), network: filepath.Join(root, "network-block.bash")}

	for _, d := range []string{w.bin, filepath.Join(root, "project"), filepath.Join(root, ".config", "systemd", "user")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	// The container limits (lib/container-limits.bash) refuse to run without the agents slice's unit.
	for _, f := range []struct {
		path, text string
		mode       os.FileMode
	}{
		{filepath.Join(root, ".config", "systemd", "user", "agents.slice"), "[Slice]\n", 0o600},
		{w.update, launcherBlock(t, "auto_update_claude_code() {", "}"), 0o600},
		{w.network, launcherBlock(t, `    if "$SCRIPT_DIR/claude-yolo" --check-network `, "    fi"), 0o600},
		{filepath.Join(w.bin, "podman"), probeFakePodman, 0o755},
		{filepath.Join(w.bin, "curl"), probeFakeCurl, 0o755},
		{filepath.Join(root, "update-run"), probeUpdateRun, 0o600},
		{filepath.Join(root, "network-run"), probeNetworkRun, 0o600},
	} {
		if err := rootfs.WriteFile(f.path, []byte(f.text), f.mode); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(root, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the Go front did not build: %v\n%s", err, raw)
	}

	return w
}

// run is the launcher's own code with the fakes and env, as its output (both streams) and status.
func (w *npProbeWorld) run(script, block string, env ...string) (string, int) {
	w.t.Helper()

	if err := os.RemoveAll(filepath.Join(w.root, "cache")); err != nil {
		w.t.Fatal(err)
	}

	body := fileText(w.t, filepath.Join(w.root, script))

	got := runLibIn(w.t, w.root, append([]string{
		"PATH=" + w.bin + ":" + os.Getenv("PATH"), "CCY_AUTO_UPDATE=0", "SCRATCH=" + w.root, "PROBE_BLOCK=" + block,
		"XDG_CONFIG_HOME=" + filepath.Join(w.root, ".config"), "CCY_MEMORY_MAX=4g",
	}, env...), nil, body)

	return got.stdout + got.stderr, got.code
}

// expect checks the status, the words that must appear and the words that must not.
func expect(t *testing.T, label string, wantRC, gotRC int, out string, present []string, absent ...string) {
	t.Helper()

	if gotRC != wantRC {
		t.Errorf("%s: status %d, want %d\n%s", label, gotRC, wantRC, out)
	}

	for _, word := range present {
		if !strings.Contains(out, word) {
			t.Errorf("%s: missing %q\n%s", label, word, out)
		}
	}

	for _, word := range absent {
		if strings.Contains(out, word) {
			t.Errorf("%s: has %q\n%s", label, word, out)
		}
	}
}

const probeRegistry = `{"name":"@anthropic-ai/claude-code","version":"2.1.3"}`

func TestTheVersionProbesSayWhatFailed(t *testing.T) {
	t.Parallel()

	w := npNewProbeWorld(t)
	update := func(env ...string) (string, int) { return w.run("update-run", w.update, env...) }

	out, rc := update("FAKE_IMAGE_OUT=2.1.3 (Claude Code)", "FAKE_REG_OUT="+probeRegistry)
	expect(t, "both read and equal: up to date", 0, rc, out, []string{"up to date (2.1.3)"})

	out, rc = update("FAKE_IMAGE_OUT=2.0.0 (Claude Code)", "FAKE_REG_OUT="+probeRegistry)
	expect(t, "behind: the update is offered", 0, rc, out, []string{"2.0.0 → 2.1.3"})

	out, rc = update("FAKE_IMAGE_EXIT=125", "FAKE_IMAGE_ERR=Error: claude-yolo:latest: image not known", "FAKE_REG_OUT="+probeRegistry)
	expect(t, "the image's probe failed: its words, the check skipped", 0, rc, out, []string{"image not known", "Skipping"}, "offline")

	out, rc = update("FAKE_IMAGE_OUT=2.0.0 (Claude Code)", "FAKE_REG_EXIT=6", "FAKE_REG_ERR=curl: (6) Could not resolve host: registry.npmjs.org")
	expect(t, "the registry unreachable: curl's words", 0, rc, out, []string{"could not be reached", "Could not resolve host"}, "offline")

	out, rc = update("FAKE_IMAGE_OUT=2.0.0 (Claude Code)", "FAKE_REG_EXIT=22", "FAKE_REG_ERR=curl: (22) The requested URL returned error: 503")
	expect(t, "the registry's error answer: said as the registry's", 0, rc, out, []string{"answered with an error", "503"}, "offline")

	if _, err := os.Stat(filepath.Join(w.root, "cache")); err != nil {
		t.Errorf("a skipped check is stamped for the day: %v", err)
	}
}

func TestTheNetworkCheckSaysWhatFailed(t *testing.T) {
	t.Parallel()

	w := npNewProbeWorld(t)
	network := func(env ...string) (string, int) { return w.run("network-run", w.network, env...) }

	out, rc := network()
	expect(t, "a network that reaches the internet passes", 0, rc, out, []string{"has internet access"})

	out, rc = network("FAKE_NET_EXIT=1", "FAKE_NET_ERR=wget: bad address 'google.com'")
	expect(t, "wget failed: no internet, with wget's words and the guide", 1, rc, out, []string{"reaches no internet", "bad address", "Debugging steps"})

	out, rc = network("FAKE_NET_EXIT=125", "FAKE_NET_ERR=Error: initializing source docker.io/library/alpine:latest: no route")
	expect(t, "the pull failed: the check could not be run, never no internet", 1, rc, out, []string{"could not be checked", "initializing source"}, "no internet", "Debugging steps")

	out, rc = network("FAKE_NET_EXIT=127", "FAKE_NET_ERR=wget: not found")
	expect(t, "no wget in the image: an image fault, never no internet", 1, rc, out, []string{"could not be checked"}, "no internet")
}
