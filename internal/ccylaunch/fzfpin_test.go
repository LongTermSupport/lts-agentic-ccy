package ccylaunch

import (
	"path/filepath"
	"regexp"
	"testing"
)

// The image build reads the fzf release it installs from fzf-pin.yml beside the Dockerfile, so
// a release tarball builds the image from itself (issue 274).
func TestTheTreeHoldsTheFzfPinTheImageBuildReads(t *testing.T) {
	t.Parallel()

	pin := fileText(t, filepath.Join(launcherDir(t), "fzf-pin.yml"))

	for _, line := range []string{
		`(?m)^fzf_version: "[0-9]+\.[0-9]+\.[0-9]+"$`,
		`(?m)^fzf_sha256_amd64: "[0-9a-f]{64}"$`,
		`(?m)^fzf_sha256_arm64: "[0-9a-f]{64}"$`,
	} {
		if !regexp.MustCompile(line).MatchString(pin) {
			t.Errorf("fzf-pin.yml has no line matching %s", line)
		}
	}
}
