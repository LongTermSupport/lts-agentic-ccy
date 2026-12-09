// Command fakecmd is the helper the differential harness's sandbox links under each fake's name
// and copies in as the Go front (package difftest): the program a launcher scenario starts
// instead of podman, tmux, date and the rest. The harness builds it once per test run. It is not
// deployed anywhere.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch/difftest"
)

// usageExit is the status of a start under a name that is no fake's, as the other commands' usage
// errors are.
const usageExit = 64

func main() {
	os.Exit(run(os.Stderr))
}

func run(stderr io.Writer) int {
	code, ok := difftest.RunHelper()
	if !ok {
		if _, err := fmt.Fprintf(stderr, "fakecmd: started as %q, which is no fake or front of a difftest sandbox\n", os.Args[0]); err != nil {
			return usageExit
		}

		return usageExit
	}

	return code
}
