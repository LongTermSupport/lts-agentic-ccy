// Package version names the ccy release a binary was built from.
//
// A release build links the tag in with
// -ldflags "-X github.com/LongTermSupport/lts-agentic-ccy/version.release=vX.Y.Z"; any other build
// reports itself as a development build, so a binary never claims a release it is not.
package version

import (
	"fmt"
	"io"
	"strings"
)

// release is set at link time by a release build, and is empty otherwise.
var release string

// development is what a build with no release linked in reports.
const development = "development"

// String returns the release this binary was built from, or "development".
func String() string {
	return Of(release)
}

// Of returns the name a build linked with the given release reports.
func Of(linked string) string {
	if linked == "" {
		return development
	}

	return linked
}

// Number returns the release this binary was built from without its leading v, which is how the
// bash launcher's CCY_VERSION names it, or "" for a build with no release linked in.
func Number() string {
	return NumberOf(release)
}

// NumberOf returns the number a build linked with the given release reports: the release without
// its leading v, or "" when none is linked or the build is a development build.
func NumberOf(linked string) string {
	if Of(linked) == development {
		return ""
	}

	return strings.TrimPrefix(linked, "v")
}

// failed is the exit status of a command that could not write its version.
const failed = 1

// Answer prints String and a newline to stdout when args is exactly --version, and says it did:
// the command then exits with the code and does nothing else. Every other command line is left
// alone. A version that cannot be written is said on stderr and exits 1, never a silent success.
func Answer(args []string, stdout, stderr io.Writer) (code int, asked bool) {
	if len(args) != 1 || args[0] != "--version" {
		return 0, false
	}

	if _, err := fmt.Fprintln(stdout, String()); err != nil {
		// With no stderr to say it on, the exit status is all that is left to report.
		if _, werr := fmt.Fprintf(stderr, "cannot write the version: %v\n", err); werr != nil {
			return failed, true
		}

		return failed, true
	}

	return 0, true
}
