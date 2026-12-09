package difftest

import (
	"os"
	"os/exec"
	"path/filepath"
)

// helperName is the file the helper is built to. The sandbox links it under each fake's name, and
// copies it in as the Go front.
const helperName = "ccy-difftest-helper"

// helperBinary is the helper built for this test run, by TestMain.
var helperBinary string

// buildHelper builds fakecmd into dir with the race detector when this test run has it, and
// without coverage counters whatever this run has: the helper is started by every fake call a
// scenario makes, adds no coverage the test binary does not already have, and under -coverpkg
// the instrumented test binary it replaces costs hundreds of times the plain build per start.
func buildHelper(dir string) (string, error) {
	out := filepath.Join(dir, helperName)
	args := []string{"build", "-trimpath", "-o", out}
	if raceEnabled {
		args = append(args, "-race")
	}
	args = append(args, "./fakecmd")

	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}

	return out, nil
}
