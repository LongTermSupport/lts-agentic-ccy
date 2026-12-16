package seatwall_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylimits"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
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
// holds a credential, and returns what the probe printed.
func run(t *testing.T, engine, image string, opts []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	limits := ccylimits.Limits{Pids: strconv.Itoa(ccylimits.PidsDefault), MemoryMiB: probeMemoryMiB}
	args := append(limits.Run(opts...), image, "sh", "-c", probeScript)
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
// CCY_SEATWALL_PROOF_IMAGE is the image (the engine is podman, or CCY_CONTAINER_ENGINE). A control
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
	checkout := t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	worker := []string{"-v", checkout + ":/workspace", "-e", "GH_TOKEN"}

	control := run(t, engine, image, worker)
	if !strings.Contains(control, "WROTE") || !strings.Contains(control, "HOLDS GH_TOKEN") {
		t.Fatalf("the control run (no wall) did not write and hold the credential, so the probe proves nothing:\n%s", control)
	}

	walled, err := seatwall.Apply(append([]string{"--label", seatwall.Label}, worker...))
	if err != nil {
		t.Fatal(err)
	}
	got := run(t, engine, image, walled)
	if !strings.Contains(got, "REFUSED") || strings.Contains(got, "WROTE") {
		t.Errorf("a write into the liaison's checkout succeeded:\n%s", got)
	}
	if strings.Contains(got, "HOLDS") {
		t.Errorf("the liaison's container holds a credential:\n%s", got)
	}
	if _, statErr := os.Stat(filepath.Join(checkout, "probe")); statErr == nil {
		t.Error("the probe file is in the host checkout")
	}
}
