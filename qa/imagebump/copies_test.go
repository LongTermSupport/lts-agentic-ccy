package imagebump_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const (
	contextDir = "files/var/local/claude-yolo/"
	sharedDir  = "files/opt/claude-yolo/"
)

// pathGit is containerGit over a tree: its diff and its file list answer only for the paths they
// are asked about, as git does.
type pathGit struct{ containerGit }

func (f pathGit) Run(ctx context.Context, dir string, args ...string) (string, error) {
	var known []string

	switch args[0] {
	case "diff":
		known = strings.Fields(f.changed)
	case "ls-files":
		known = []string{contextDir + "entrypoint.sh", contextDir + "other", sharedDir + "skills/browsing/SKILL.md"}
	default:
		return f.containerGit.Run(ctx, dir, args...)
	}

	var found []string

	for _, name := range known {
		for _, path := range args[slices.Index(args, "--")+1:] {
			path = strings.TrimPrefix(path, ":(top)")
			if name == path || strings.HasPrefix(name, path+"/") {
				found = append(found, name)

				break
			}
		}
	}

	return strings.Join(found, "\n"), nil
}

func copying(changed, lines string) pathGit {
	f := files("2.0.0", "2.0.0", "2.0.0")
	f["HEAD:"+imagebump.DockerfilePath] += lines
	f["v1.0.0:"+imagebump.LauncherPath] = launcherRequiring("2.0.0")

	return pathGit{containerGit{changed: changed, files: f}}
}

func TestAChangedCopiedFileUnderTheSameContainerVersionIsRefused(t *testing.T) {
	t.Parallel()

	entrypoint := contextDir + "entrypoint.sh"
	skill := sharedDir + "skills/browsing/SKILL.md"

	for name, c := range map[string]struct{ line, changed string }{
		"a file":                   {"COPY entrypoint.sh /usr/local/bin/entrypoint.sh\n", entrypoint},
		"a directory":              {"COPY skills/ /opt/skills/\n", skill},
		"several sources":          {"COPY other entrypoint.sh skills /opt/\n", entrypoint},
		"flags before a source":    {"COPY --chown=root:root --chmod=755 entrypoint.sh /usr/local/bin/\n", entrypoint},
		"a lower case directive":   {"copy ./entrypoint.sh /usr/local/bin/\n", entrypoint},
		"a continued line":         {"COPY entrypoint.sh \\\n    # why\n\n    /usr/local/bin/\n", entrypoint},
		"a file of the other tree": {"COPY skills/browsing/SKILL.md /opt/\n", skill},
	} {
		verdict, err := imagebump.CheckContainer(context.Background(), copying(c.changed, c.line), ".")
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		if verdict.OK() || !strings.Contains(verdict.Message(), c.changed) {
			t.Errorf("%s: a changed %s passed", name, c.changed)
		}
	}
}

func TestAChangedFileTheImageDoesNotCopyNeedsNoNewContainerVersion(t *testing.T) {
	t.Parallel()

	git := copying(contextDir+"claude-yolo", "COPY entrypoint.sh /usr/local/bin/\nCOPY --from=builder /out/claude-yolo /usr/bin/\n")

	verdict, err := imagebump.CheckContainer(context.Background(), git, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !verdict.OK() {
		t.Fatalf("a file the image does not copy was refused: %s", verdict.Message())
	}
}

// A form the rule cannot read, or a source it cannot find, is a rule with no verdict, never a
// source left unwatched.
func TestACopyTheRuleCannotReadIsNotAPass(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"ADD entrypoint.sh /usr/local/bin/\n",
		"COPY [\"entrypoint.sh\", \"/usr/local/bin/\"]\n",
		"COPY ${SOURCE} /usr/local/bin/\n",
		"COPY <<EOF /etc/motd\n",
		"COPY --parents entrypoint.sh /usr/local/bin/\n",
		"COPY ../outside /usr/local/bin/\n",
		"COPY entrypoint.sh\n",
		"COPY no-such-file /usr/local/bin/\n",
		"COPY entrypoint.sh no-such-file /usr/local/bin/\n",
		"COPY \"entrypoint.sh\" /usr/local/bin/\n",
		"RUN --mount=type=bind,target=/x true\n",
		"RUN --mount=target=/x true\n",
		"# escape=`\n",
	} {
		if _, err := imagebump.CheckContainer(context.Background(), copying("", line), "."); err == nil {
			t.Errorf("%q gave a verdict", line)
		}
	}
}

func TestAMountThatReadsNothingFromTheContextIsNotASource(t *testing.T) {
	t.Parallel()

	lines := "RUN --mount=type=cache,target=/c true\nRUN --mount=type=bind,from=builder,target=/x true\n"

	if _, err := imagebump.CheckContainer(context.Background(), copying("", lines), "."); err != nil {
		t.Fatal(err)
	}
}

func TestAChangedFileOfTheOtherContextTreeNeedsANewRelease(t *testing.T) {
	t.Parallel()

	verdict, err := imagebump.Check(context.Background(), copying(sharedDir+"docs/guide.txt", ""), ".")
	if err != nil {
		t.Fatal(err)
	}

	if verdict.OK() {
		t.Fatal("a changed file under files/opt passed under the tag's CCY_VERSION")
	}
}

// The real Dockerfile and tree: every source it copies is found.
func TestEveryCopySourceInTheRealDockerfileResolves(t *testing.T) {
	t.Parallel()

	paths, err := imagebump.CopiedPaths(context.Background(), bashlimits.OSGit{}, reporoot.Dir(t))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{contextDir + "entrypoint.sh", sharedDir + "docs/CCY-GUIDE.txt", sharedDir + "optional"} {
		if !slices.Contains(paths, want) {
			t.Errorf("%s is not among the copied paths", want)
		}
	}
}
