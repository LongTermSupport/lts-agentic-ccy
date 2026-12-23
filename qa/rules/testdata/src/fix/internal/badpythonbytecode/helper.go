package badpythonbytecode

import "os/exec"

// Not a test file: the rule judges tests only, so this run is not flagged.
func runInAHelper(script string) *exec.Cmd {
	return exec.Command("python3", script)
}
