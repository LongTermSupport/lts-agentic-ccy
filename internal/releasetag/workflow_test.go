package releasetag

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"go.yaml.in/yaml/v3"
)

type step struct {
	Uses            string `yaml:"uses"`
	Run             string `yaml:"run"`
	If              string `yaml:"if"`
	ContinueOnError bool   `yaml:"continue-on-error"`
}

type job struct {
	Needs string `yaml:"needs"`
	If    string `yaml:"if"`
	Steps []step `yaml:"steps"`
}

// lineStep is the index of the one step of j with line as a whole line of its script; the step
// must be one that always runs and fails the job.
func lineStep(t *testing.T, j job, line string) int {
	t.Helper()
	found := -1
	for i, s := range j.Steps {
		for _, have := range strings.Split(s.Run, "\n") {
			if strings.TrimSpace(have) != line {
				continue
			}
			if found >= 0 || s.If != "" || s.ContinueOnError || !strings.HasPrefix(s.Run, "set -euo pipefail\n") {
				t.Fatalf("%q must be in one unconditional step that fails the job", line)
			}
			found = i
		}
	}
	if found < 0 {
		t.Fatalf("release.yml has no step running %q", line)
	}
	return found
}

// The release verifies the tag's signature before anything is built or signed, and publishes the
// manifest listed in the checksums it signs.
func TestTheReleaseWorkflowVerifiesTheTagAndPublishesTheManifest(t *testing.T) {
	text, err := rootfs.ReadFile(filepath.Join(modroot.Dir(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]job `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(text, &workflow); err != nil {
		t.Fatal(err)
	}
	build, smoke, release := workflow.Jobs["build"], workflow.Jobs["smoke"], workflow.Jobs["release"]
	if smoke.Needs != "build" || release.Needs != "smoke" || build.If+smoke.If+release.If != "" {
		t.Fatal("signing no longer waits on the build job, where the tag is verified")
	}
	for name, j := range workflow.Jobs {
		for _, s := range j.Steps {
			if name != "release" && strings.Contains(s.Run, "ssh-keygen -Y sign") {
				t.Errorf("job %s signs, outside the job that waits on the tag's verification", name)
			}
		}
	}

	verify := lineStep(t, build, `go run ./internal/releasetag/verify . "$TAG" "$GITHUB_SHA" "$DEFAULT"`)
	manifest := lineStep(t, build, `go run ./internal/releasemanifest/gen . "$TAG" "$GITHUB_SHA" > dist/ccy-manifest.json`)
	// The manifest digests what is packed, so the files the release writes must exist first.
	script := build.Steps[manifest].Run
	for _, written := range []string{"> VERSION\n", "> files/var/local/claude-yolo/source-commit\n"} {
		if at := strings.Index(script, written); at < 0 || at > strings.Index(script, "go run ./internal/releasemanifest/gen ") {
			t.Errorf("the manifest's step does not write %q before the manifest", written)
		}
	}
	upload := slices.IndexFunc(build.Steps, func(s step) bool { return strings.HasPrefix(s.Uses, "actions/upload-artifact@") })
	if verify >= manifest || manifest >= upload {
		t.Errorf("want verify (%d) before the manifest (%d) before the upload (%d)", verify, manifest, upload)
	}

	sums := lineStep(t, release, `sha256sum -- * > sha256sums.txt`)
	sign := lineStep(t, release, `ssh-keygen -Y sign -f "$keydir/key" -n file dist/sha256sums.txt`)
	publish := lineStep(t, release, `--notes "ccy $TAG" dist/*`)
	if sums >= sign || sign >= publish {
		t.Errorf("want checksums (%d), then signature (%d), then publication (%d)", sums, sign, publish)
	}
}
