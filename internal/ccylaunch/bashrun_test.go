package ccylaunch

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// bashResult is what a script printed and how it ended.
type bashResult struct {
	stdout, stderr string
	code           int
}

// runBash runs script on bash's stdin with args as $1 and up, so no program text is ever passed as
// a -c argument and each value reaches the script as a word, never as code. A script that cannot
// start fails the test; one that exits non-zero is a result.
func runBash(t *testing.T, script string, args ...string) bashResult {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "bash", append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(script)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}
