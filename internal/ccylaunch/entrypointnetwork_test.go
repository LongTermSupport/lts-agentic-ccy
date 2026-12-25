package ccylaunch

import (
	"path/filepath"
	"regexp"
	"testing"
)

// networkTool is a program that reaches the network from a shell line.
var networkTool = regexp.MustCompile(`(?m)^[^#\n]*\b(curl|wget)\b`)

// The container entrypoint makes no network call of its own. A start-up step that needs the
// network is a Go helper with a retry and a pinned fallback: a single short curl in the entrypoint
// failed on a cold network after a power cut, left known_hosts empty, and every git operation on
// an ssh alias then failed host-key verification (issue 168).
func TestTheEntrypointReachesNoNetworkItself(t *testing.T) {
	t.Parallel()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	if hit := networkTool.FindString(entrypoint); hit != "" {
		t.Fatalf("the entrypoint calls a network tool in a start-up step: %q; move the step into a Go helper "+
			"that retries and has a fallback that does not depend on the network", hit)
	}
}
