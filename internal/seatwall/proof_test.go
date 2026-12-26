package seatwall_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylimits"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

const (
	proofImageEnv  = "CCY_SEATWALL_PROOF_IMAGE"
	probeValue     = "seatwall-probe-value"
	probeMemoryMiB = 512
	// the shell the container runs: it tries to write into the checkout and prints which of the
	// credential variables it holds.
	probeScript = `if touch /workspace/probe 2>/dev/null; then echo WROTE; else echo REFUSED; fi; ` +
		`for v in GH_TOKEN SSH_AUTH_SOCK; do eval "[ -n \"\${$v:-}\" ]" && echo "HOLDS $v"; done; ` +
		`ls /root/.ssh/ccy-keys >/dev/null 2>&1 && echo "HOLDS ssh-keys"; echo DONE`
)

// run starts a container from image with opts, the probe in it and a host environment that
// holds a credential, and returns what the probe printed. A non-empty entrypoint replaces the
// image's own (a shell, to probe the mounts alone); empty runs the image's real entrypoint.
func run(t *testing.T, engine, image, entrypoint string, opts []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbound.Wait)
	defer cancel()
	limits := ccylimits.Limits{Pids: strconv.Itoa(ccylimits.PidsDefault), MemoryMiB: probeMemoryMiB}
	command := []string{"sh", "-c", probeScript}
	if entrypoint != "" {
		opts = append(slices.Clone(opts), "--entrypoint", entrypoint)
		command = []string{"-c", probeScript}
	}
	args := append(append(limits.Run(opts...), image), command...)
	res, err := execx.OS{}.Run(ctx, execx.Cmd{Name: engine, Args: args, Env: []string{"GH_TOKEN=" + probeValue}})
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", engine, strings.Join(args, " "), err, res.Stderr)
	}
	return string(res.Stdout)
}

// A real-host check (the liaison launch contract, item 6; issue 203): a container started with
// the wall's run arguments cannot write into the checkout and holds no credential, key or agent.
// It needs a rootless engine on a host where ccy's agents slice is installed (every ccy
// container runs in it, so the run carries ccy's limit set) and an image with a shell, so it
// runs only where the image is named:
// CCY_SEATWALL_PROOF_IMAGE is the image (the engine is podman, or CCY_CONTAINER_ENGINE). It is run
// twice walled: with a shell for the mounts alone, and with the image's real entrypoint in its
// read-only-seat mode, which must start without a token and keep its state out of the checkout. A control
// run without the wall writes and holds the credential, so the proof cannot pass because the
// probe itself is broken.
func TestRealEngineLiaisonCannotWriteAndHoldsNoCredential(t *testing.T) {
	image := os.Getenv(proofImageEnv)
	if image == "" {
		t.Skip("real-host check: set " + proofImageEnv + " to an image with sh, with a rootless engine on PATH")
	}
	engine := os.Getenv("CCY_CONTAINER_ENGINE")
	if engine == "" {
		engine = "podman"
	}
	// The entrypoint's git preflight needs a repository at /workspace.
	checkout, seats := t.TempDir(), t.TempDir()
	if res, err := (execx.OS{}).Run(context.Background(), execx.Cmd{Name: "git", Args: []string{"init", "-q", checkout}}); err != nil {
		t.Fatalf("git init: %v\n%s", err, res.Stderr)
	}
	worker := []string{"-v", checkout + ":/workspace", "-v", seats + ":" + paths.SessionSeatMount + ":rw", "-e", "GH_TOKEN"}

	control := run(t, engine, image, "sh", worker)
	if !strings.Contains(control, "WROTE") || !strings.Contains(control, "HOLDS GH_TOKEN") {
		t.Fatalf("the control run (no wall) did not write and hold the credential, so the probe proves nothing:\n%s", control)
	}

	walled, err := seatwall.Apply(append([]string{"--label", seatwall.Label}, worker...))
	if err != nil {
		t.Fatal(err)
	}
	for name, entrypoint := range map[string]string{"the mounts alone": "sh", "the image's real entrypoint": ""} {
		got := run(t, engine, image, entrypoint, walled)
		if !strings.Contains(got, "REFUSED") || strings.Contains(got, "WROTE") || !strings.Contains(got, "DONE") {
			t.Errorf("%s: a write into the liaison's checkout succeeded, or the probe did not run:\n%s", name, got)
		}
		if strings.Contains(got, "HOLDS") {
			t.Errorf("%s: the liaison's container holds a credential:\n%s", name, got)
		}
	}
	if _, statErr := os.Stat(filepath.Join(checkout, "probe")); statErr == nil {
		t.Error("the probe file is in the host checkout")
	}
	if _, statErr := os.Stat(filepath.Join(checkout, ".claude")); statErr == nil {
		t.Error("the entrypoint created .claude inside the checkout: the agent's state is not beside it")
	}
}
