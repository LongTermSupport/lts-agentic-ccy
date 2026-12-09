package imagebump_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
)

// fakeGit answers the three questions the rule asks, from a table keyed by the git subcommand.
type fakeGit struct {
	tag      string
	changed  string
	atRef    map[string]string
	describe error
}

func (f fakeGit) Run(_ context.Context, _ string, args ...string) (string, error) {
	switch args[0] {
	case "describe":
		return f.tag + "\n", f.describe
	case "diff":
		return f.changed, nil
	case "show":
		text, ok := f.atRef[args[1]]
		if !ok {
			return "", errors.New("no such path at ref: " + args[1])
		}

		return text, nil
	}

	return "", errors.New("unexpected git " + strings.Join(args, " "))
}

func launcher(version string) string {
	return "#!/bin/bash\nCCY_VERSION=\"" + version + "\"  # a note\nREQUIRED_CONTAINER_VERSION=\"1\"\n"
}

func TestAnImageSourceChangeWithoutABumpIsRefused(t *testing.T) {
	t.Parallel()

	git := fakeGit{
		tag:     "v0.1.1",
		changed: "files/var/local/claude-yolo/Dockerfile\n",
		atRef: map[string]string{
			"v0.1.1:" + imagebump.LauncherPath: launcher("0.1.1"),
			"HEAD:" + imagebump.LauncherPath:   launcher("0.1.1"),
		},
	}

	verdict, err := imagebump.Check(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if verdict.OK() {
		t.Fatal("a changed Dockerfile under the tag's own CCY_VERSION passed")
	}

	if got := verdict.Message(); !strings.Contains(got, "v0.1.1") || !strings.Contains(got, "Dockerfile") {
		t.Errorf("the message names neither the tag nor the changed file: %q", got)
	}
}

func TestAnImageSourceChangeWithABumpPasses(t *testing.T) {
	t.Parallel()

	git := fakeGit{
		tag:     "v0.1.1",
		changed: "files/var/local/claude-yolo/Dockerfile\n",
		atRef: map[string]string{
			"v0.1.1:" + imagebump.LauncherPath: launcher("0.1.1"),
			"HEAD:" + imagebump.LauncherPath:   launcher("0.1.2"),
		},
	}

	verdict, err := imagebump.Check(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.OK() {
		t.Fatalf("a bumped version was refused: %s", verdict.Message())
	}
}

func TestNoImageSourceChangeNeedsNoBump(t *testing.T) {
	t.Parallel()

	git := fakeGit{tag: "v0.1.1", changed: "", atRef: map[string]string{
		"v0.1.1:" + imagebump.LauncherPath: launcher("0.1.1"),
		"HEAD:" + imagebump.LauncherPath:   launcher("0.1.1"),
	}}

	verdict, err := imagebump.Check(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.OK() {
		t.Fatalf("an unchanged image was refused: %s", verdict.Message())
	}
}

func TestARepositoryWithNoReleaseTagCannotBeJudged(t *testing.T) {
	t.Parallel()

	git := fakeGit{describe: errors.New("fatal: No names found")}

	if _, err := imagebump.Check(context.Background(), git, "."); err == nil {
		t.Fatal("a repository with no tag was judged instead of refused")
	}
}

func TestALauncherWithoutAVersionLineCannotBeJudged(t *testing.T) {
	t.Parallel()

	git := fakeGit{
		tag:     "v0.1.1",
		changed: "files/var/local/claude-yolo/Dockerfile\n",
		atRef: map[string]string{
			"v0.1.1:" + imagebump.LauncherPath: launcher("0.1.1"),
			"HEAD:" + imagebump.LauncherPath:   "#!/bin/bash\n",
		},
	}

	if _, err := imagebump.Check(context.Background(), git, "."); err == nil {
		t.Fatal("a launcher with no CCY_VERSION line was judged")
	}
}

func TestRunReportsEachOutcomeWithItsExitCode(t *testing.T) {
	t.Parallel()

	same := map[string]string{
		"v0.1.1:" + imagebump.LauncherPath:   launcher("0.1.1"),
		"HEAD:" + imagebump.LauncherPath:     launcher("0.1.1"),
		"v0.1.1:" + imagebump.DockerfilePath: dockerfile("1"),
		"HEAD:" + imagebump.DockerfilePath:   dockerfile("1"),
	}
	cases := map[string]struct {
		git  fakeGit
		code int
		out  string
	}{
		"clean":     {fakeGit{tag: "v0.1.1", atRef: same}, imagebump.ExitOK, "agree with v0.1.1"},
		"refused":   {fakeGit{tag: "v0.1.1", changed: "go.mod\n", atRef: same}, imagebump.ExitFailure, "bump it"},
		"cannotrun": {fakeGit{describe: errors.New("no tags")}, imagebump.ExitCannotRun, "no tags"},
	}

	for name, tc := range cases {
		var out, errOut strings.Builder

		if got := imagebump.Run(context.Background(), tc.git, ".", &out, &errOut); got != tc.code {
			t.Errorf("%s: exit %d, want %d", name, got, tc.code)
		}

		if !strings.Contains(out.String()+errOut.String(), tc.out) {
			t.Errorf("%s: output %q lacks %q", name, out.String()+errOut.String(), tc.out)
		}
	}
}
