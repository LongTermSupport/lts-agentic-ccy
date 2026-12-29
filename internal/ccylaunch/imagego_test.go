package ccylaunch

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The base image installs one Go with GOTOOLCHAIN=local, so it never downloads another. An image
// Go older than a go directive or toolchain line of a repository run in it cannot build that
// repository, and its gate cannot run (issue 121).
var (
	imageGoVersion  = regexp.MustCompile(`(?m)^ARG GO_VERSION="([0-9]+\.[0-9]+(?:\.[0-9]+)?)"`)
	imageGoSum      = regexp.MustCompile(`(?m)^ARG GO_SHA256_(AMD64|ARM64)="([0-9a-f]{64})"`)
	builderGoTag    = regexp.MustCompile(`(?m)^FROM golang:([0-9]+\.[0-9]+\.[0-9]+) AS ccy-builder`)
	goDirective     = regexp.MustCompile(`(?m)^go ([0-9]+\.[0-9]+(?:\.[0-9]+)?)\s*$`)
	toolchainLine   = regexp.MustCompile(`(?m)^toolchain go([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	goModOutOfScope = map[string]bool{"testdata": true, "untracked": true, ".git": true}
)

// goVersion is a Go version's three numbers; a missing patch is 0, as in a go directive.
func goVersion(text string) ([3]int, error) {
	var out [3]int

	parts := strings.Split(text, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, fmt.Errorf("%q is not a Go version", text)
	}

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, fmt.Errorf("%q is not a Go version: %w", text, err)
		}

		out[i] = n
	}

	return out, nil
}

// goBehind names each requirement the image's Go is older than.
func goBehind(image string, requirements map[string]string) ([]string, error) {
	have, err := goVersion(image)
	if err != nil {
		return nil, err
	}

	var behind []string

	for where, text := range requirements {
		need, err := goVersion(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}

		if have[0] < need[0] || have[0] == need[0] && (have[1] < need[1] || have[1] == need[1] && have[2] < need[2]) {
			behind = append(behind, fmt.Sprintf("%s needs Go %s, the image has %s", where, text, image))
		}
	}

	sort.Strings(behind)

	return behind, nil
}

func TestGoBehindNamesEveryRequirementAboveTheImage(t *testing.T) {
	t.Parallel()

	reqs := map[string]string{"go.mod go": "1.27", "go.mod toolchain": "1.26.11", "qa/go.mod go": "1.26.10"}

	got, err := goBehind("1.26.0", reqs)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 3 {
		t.Fatalf("the image Go 1.26.0 is behind all three requirements, got %v", got)
	}
}

func TestGoBehindAcceptsAnImageAtOrAboveEveryRequirement(t *testing.T) {
	t.Parallel()

	reqs := map[string]string{"a": "1.27", "b": "1.26.11", "c": "1.27.4"}

	got, err := goBehind("1.27.4", reqs)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 0 {
		t.Fatalf("1.27.4 meets 1.27, 1.26.11 and 1.27.4, got %v", got)
	}
}

func TestGoBehindIsPerNumberNotPerString(t *testing.T) {
	t.Parallel()

	got, err := goBehind("1.9.0", map[string]string{"a": "1.10"})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 {
		t.Fatalf("1.9.0 is older than 1.10, got %v", got)
	}
}

func TestGoBehindRefusesATextThatIsNotAVersion(t *testing.T) {
	t.Parallel()

	if _, err := goBehind("1.27.4", map[string]string{"a": "latest"}); err == nil {
		t.Fatal("a requirement that is not a version must fail, never pass")
	}

	if _, err := goBehind("1.x", nil); err == nil {
		t.Fatal("an image Go that is not a version must fail")
	}
}

// requirements are every go directive and toolchain line of every module in this tree.
func requirements(t *testing.T) map[string]string {
	t.Helper()

	root := modroot.Dir(t)
	reqs := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() && goModOutOfScope[entry.Name()] {
			return filepath.SkipDir
		}

		if entry.IsDir() || entry.Name() != "go.mod" {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		text := fileText(t, path)

		directive := goDirective.FindStringSubmatch(text)
		if directive == nil {
			t.Errorf("%s has no go directive", rel)
		} else {
			reqs[rel+" go directive"] = directive[1]
		}

		if toolchain := toolchainLine.FindStringSubmatch(text); toolchain != nil {
			reqs[rel+" toolchain"] = toolchain[1]
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(reqs) == 0 {
		t.Fatal("no go.mod found: the walk is looking in the wrong place")
	}

	return reqs
}

func TestTheImagesGoIsNotOlderThanAnyModuleHere(t *testing.T) {
	t.Parallel()

	image := imageGoVersion.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	if image == nil {
		t.Fatal(`the Dockerfile has no ARG GO_VERSION="X.Y.Z"`)
	}

	behind, err := goBehind(image[1], requirements(t))
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range behind {
		t.Error(line + ": raise GO_VERSION and both GO_SHA256 values in the Dockerfile (issue 121)")
	}
}

func TestTheImagesGoHasAChecksumForBothArchitectures(t *testing.T) {
	t.Parallel()

	sums := map[string]bool{}
	for _, match := range imageGoSum.FindAllStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")), -1) {
		sums[match[1]] = true
	}

	for _, arch := range []string{"AMD64", "ARM64"} {
		if !sums[arch] {
			t.Errorf("the Dockerfile has no ARG GO_SHA256_%s of 64 hex digits", arch)
		}
	}
}

// The builder stage compiles ccy's commands with the go.mod toolchain line and the same GOTOOLCHAIN
// =local rule, so its tag follows that line; the image build also fails on a mismatch.
func TestTheBuilderGoIsTheToolchainGoModPins(t *testing.T) {
	t.Parallel()

	builder := builderGoTag.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	if builder == nil {
		t.Fatal("the Dockerfile has no FROM golang:X.Y.Z AS ccy-builder")
	}

	pinned := toolchainLine.FindStringSubmatch(fileText(t, filepath.Join(modroot.Dir(t), "go.mod")))
	if pinned == nil {
		t.Fatal("go.mod has no toolchain line")
	}

	if builder[1] != pinned[1] {
		t.Errorf("the builder stage is golang:%s, go.mod pins toolchain go%s", builder[1], pinned[1])
	}
}
