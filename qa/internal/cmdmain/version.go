// Package cmdmain is the QA commands' answer to --version. The rest of what their main packages
// share is the kit's qakit/cmdmain; this stays here because the release build links the tag into
// it by this package's path.
package cmdmain

import (
	"fmt"
	"io"
)

// release is the release tag a release build links in with
// -ldflags "-X github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain.release=vX.Y.Z"; any
// other build leaves it empty and reports itself as a development build, so a binary never claims
// a release it is not.
var release string

// development is what a build with no release linked in reports.
const development = "development"

// AnswersVersion is a command's main answering --version before anything else: when the arguments
// are exactly --version it prints the release this binary was built from and reports that it
// answered, with the exit code to use. The release's smoke job runs every command it ships with
// --version and requires the tag. A version that could not be written never reached the reader, so
// it exits with the command's cannot-run code and says so on stderr: success would hide it.
func AnswersVersion(args []string, out, errOut io.Writer, cannotRun int) (int, bool) {
	return handleVersion(args, out, errOut, cannotRun, release)
}

func handleVersion(args []string, out, errOut io.Writer, cannotRun int, linked string) (int, bool) {
	answered, err := answerVersion(args, out, linked)
	if err != nil {
		// If stderr is lost too, the exit code still says the version did not arrive.
		fmt.Fprintf(errOut, "ERROR: %v\n", err)
		return cannotRun, true
	}
	return 0, answered
}

func answerVersion(args []string, out io.Writer, linked string) (bool, error) {
	if len(args) != 1 || args[0] != "--version" {
		return false, nil
	}
	if linked == "" {
		linked = development
	}
	if _, err := fmt.Fprintln(out, linked); err != nil {
		return true, fmt.Errorf("the version could not be written: %w", err)
	}
	return true, nil
}
