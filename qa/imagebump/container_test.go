package imagebump_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
)

// The image carries a version of its own: the Dockerfile's LABEL claude-yolo-version, which the
// launcher's REQUIRED_CONTAINER_VERSION must equal, and which moves with the image's content. A
// launcher that requires a version the image does not carry rebuilds on every launch; an image
// that changed under the same version is never rebuilt where it is already built.

// containerGit answers the questions the rule asks: the last tag, the image-content diff, and
// files by "ref:path".
type containerGit struct {
	changed string
	files   map[string]string
}

func (f containerGit) Run(_ context.Context, _ string, args ...string) (string, error) {
	switch args[0] {
	case "describe":
		return "v1.0.0\n", nil
	case "diff":
		return f.changed, nil
	case "show":
		text, ok := f.files[args[1]]
		if !ok {
			return "", errors.New("no such path at ref: " + args[1])
		}

		return text, nil
	}

	return "", errors.New("unexpected git " + strings.Join(args, " "))
}

func dockerfile(label string) string {
	return "FROM scratch\nLABEL claude-yolo-version=\"" + label + "\"\n"
}

func launcherRequiring(required string) string {
	return "#!/bin/bash\nCCY_VERSION=\"1.0.0\"\nREQUIRED_CONTAINER_VERSION=\"" + required + "\"\n"
}

func files(taggedLabel, headLabel, headRequired string) map[string]string {
	return map[string]string{
		"v1.0.0:" + imagebump.DockerfilePath: dockerfile(taggedLabel),
		"HEAD:" + imagebump.DockerfilePath:   dockerfile(headLabel),
		"HEAD:" + imagebump.LauncherPath:     launcherRequiring(headRequired),
	}
}

func TestALauncherRequiringAVersionTheImageDoesNotCarryIsRefused(t *testing.T) {
	t.Parallel()

	verdict, err := imagebump.CheckContainer(context.Background(), containerGit{files: files("2.0.0", "2.0.1", "2.0.0")}, ".")
	if err != nil {
		t.Fatal(err)
	}

	if verdict.OK() {
		t.Fatal("a launcher requiring 2.0.0 of an image labelled 2.0.1 passed")
	}

	for _, says := range []string{"LABEL claude-yolo-version", "REQUIRED_CONTAINER_VERSION", "2.0.1", "2.0.0"} {
		if !strings.Contains(verdict.Message(), says) {
			t.Errorf("the message %q does not say %q", verdict.Message(), says)
		}
	}
}

func TestAChangedImageSourceUnderTheSameContainerVersionIsRefused(t *testing.T) {
	t.Parallel()

	git := containerGit{changed: "internal/ccystart/signers.go\n", files: files("2.0.0", "2.0.0", "2.0.0")}

	verdict, err := imagebump.CheckContainer(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if verdict.OK() {
		t.Fatal("a changed image source under the tag's own container version passed")
	}

	for _, says := range []string{"signers.go", "v1.0.0", "LABEL claude-yolo-version", "REQUIRED_CONTAINER_VERSION"} {
		if !strings.Contains(verdict.Message(), says) {
			t.Errorf("the message %q does not say %q", verdict.Message(), says)
		}
	}
}

func TestAChangedImageSourceWithTheContainerVersionMovedTogetherPasses(t *testing.T) {
	t.Parallel()

	git := containerGit{changed: "internal/ccystart/signers.go\n", files: files("2.0.0", "2.0.1", "2.0.1")}

	verdict, err := imagebump.CheckContainer(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.OK() {
		t.Fatalf("a moved container version was refused: %s", verdict.Message())
	}
}

func TestNoChangedImageSourceNeedsNoNewContainerVersion(t *testing.T) {
	t.Parallel()

	verdict, err := imagebump.CheckContainer(context.Background(), containerGit{files: files("2.0.0", "2.0.0", "2.0.0")}, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.OK() {
		t.Fatalf("an unchanged image was refused: %s", verdict.Message())
	}
}

func TestAMissingLabelIsARuleThatCannotRunNotAPass(t *testing.T) {
	t.Parallel()

	broken := files("2.0.0", "2.0.0", "2.0.0")
	broken["HEAD:"+imagebump.DockerfilePath] = "FROM scratch\n"

	if _, err := imagebump.CheckContainer(context.Background(), containerGit{files: broken}, "."); err == nil {
		t.Fatal("a Dockerfile with no LABEL claude-yolo-version gave a verdict")
	}
}
