package imagebump_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
)

const contextDir = "files/var/local/claude-yolo/"

// pathGit is containerGit with a diff that answers only for the paths it is asked about, as git
// does.
type pathGit struct{ containerGit }

func (f pathGit) Run(ctx context.Context, dir string, args ...string) (string, error) {
	if args[0] != "diff" {
		return f.containerGit.Run(ctx, dir, args...)
	}

	asked := args[slices.Index(args, "--")+1:]

	var found []string

	for _, changed := range strings.Fields(f.changed) {
		for _, path := range asked {
			path = strings.TrimPrefix(path, ":(top)")
			if changed == path || strings.HasPrefix(changed, path+"/") {
				found = append(found, changed)

				break
			}
		}
	}

	return strings.Join(found, "\n"), nil
}

func copying(changed, lines string) pathGit {
	f := files("2.0.0", "2.0.0", "2.0.0")
	f["HEAD:"+imagebump.DockerfilePath] += lines

	return pathGit{containerGit{changed: changed, files: f}}
}

func TestAChangedCopiedFileUnderTheSameContainerVersionIsRefused(t *testing.T) {
	t.Parallel()

	for name, line := range map[string]string{
		"a file":                 "COPY entrypoint.sh /usr/local/bin/entrypoint.sh\n",
		"a directory":            "COPY skills/ /opt/skills/\n",
		"several sources":        "COPY other entrypoint.sh skills /opt/\n",
		"flags before a source":  "COPY --chown=root:root --chmod=755 entrypoint.sh /usr/local/bin/\n",
		"a lower case directive": "copy ./entrypoint.sh /usr/local/bin/\n",
		"a continued line":       "COPY entrypoint.sh \\\n    # why\n    /usr/local/bin/\n",
	} {
		changed := contextDir + "entrypoint.sh"
		if name == "a directory" {
			changed = contextDir + "skills/browsing/SKILL.md"
		}

		verdict, err := imagebump.CheckContainer(context.Background(), copying(changed, line), ".")
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		if verdict.OK() || !strings.Contains(verdict.Message(), changed) {
			t.Errorf("%s: a changed %s passed", name, changed)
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

// A form the rule cannot read is a rule with no verdict, never a source left unwatched.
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
	} {
		if _, err := imagebump.CheckContainer(context.Background(), copying("", line), "."); err == nil {
			t.Errorf("%q gave a verdict", line)
		}
	}
}
