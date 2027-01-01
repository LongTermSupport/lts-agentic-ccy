package ccystart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const childSkill = "---\nname: child-claude\n---\n"

// itemsStart starts a session off the bus, with env added to its environment.
func (f fixture) itemsStart(t *testing.T, env ...string) outcome {
	t.Helper()

	vars := map[string]string{envMembership: membershipOff}
	for i := 0; i+1 < len(env); i += 2 {
		vars[env[i]] = env[i+1]
	}

	return f.goRun(t, vars, []string{"true"})
}

func (f fixture) mustStart(t *testing.T, env ...string) outcome {
	t.Helper()

	got := f.itemsStart(t, env...)
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	return got
}

func (f fixture) state(name string) string { return filepath.Join(f.paths.StateDir, name) }

func (f fixture) image(name string) string { return filepath.Join(f.paths.ImageRoot, name) }

func wantText(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != want {
		t.Errorf("%s holds %q, want %q", path, got, want)
	}
}

func wantGone(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s is still there (%v)", path, err)
	}
}

func removeTree(t *testing.T, path string) {
	t.Helper()

	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func TestTheStateDirectoryFollowsTheImage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.image("skills/old/SKILL.md"), "old\n")
	writeFile(t, f.image("skills/browsing/extra.md"), "extra\n")
	writeFile(t, f.state("skills/mine/SKILL.md"), "mine\n")
	f.mustStart(t)
	wantText(t, f.state("skills/old/SKILL.md"), "old\n")

	removeTree(t, f.image("skills/old"))
	removeTree(t, f.image("skills/browsing/extra.md"))
	writeFile(t, f.image("skills/browsing/SKILL.md"), "newer\n")
	writeFile(t, f.image("plugins/phpantom-lsp/.claude-plugin/plugin.json"), "{\"v\":2}\n")

	got := f.mustStart(t)

	wantGone(t, f.state("skills/old"))
	wantGone(t, f.state("skills/browsing/extra.md"))
	wantText(t, f.state("skills/browsing/SKILL.md"), "newer\n")
	wantText(t, f.state("plugins/phpantom-lsp/.claude-plugin/plugin.json"), "{\"v\":2}\n")
	wantText(t, f.state("skills/mine/SKILL.md"), "mine\n")

	if !strings.Contains(got.stderr, "skills/old") {
		t.Errorf("the removal is not said: %q", got.stderr)
	}
}

func TestTheChildClaudeSkillFollowsTheMode(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.mustStart(t, "CCY_CHILD_CLAUDE", "1")
	wantText(t, f.state("skills/child-claude/SKILL.md"), childSkill)

	f.mustStart(t)
	wantGone(t, f.state("skills/child-claude"))
}

// A skill installed before there was a record is recognised by the name in its own front matter.
func TestAnUnrecordedChildClaudeSkillIsRemovedOnlyWhenItIsTheShippedOne(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.state("skills/child-claude/SKILL.md"), childSkill)
	f.mustStart(t)
	wantGone(t, f.state("skills/child-claude"))

	writeFile(t, f.state("skills/child-claude/SKILL.md"), "---\nname: my-own\n---\n")
	got := f.mustStart(t)
	wantText(t, f.state("skills/child-claude/SKILL.md"), "---\nname: my-own\n---\n")

	if !strings.Contains(got.stderr, "left untouched") {
		t.Errorf("the skill that was kept is not said: %q", got.stderr)
	}
}

// The record is in the project's directory, so it is not trusted to name what may be removed.
func TestARecordNamingAnythingButAnImageItemRefusesTheStart(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"settings.json", "skills", "skills/..", "skills/../settings.json", "skills/a/b", "../outside", "/etc"} {
		f := newFixture(t)
		writeFile(t, f.state("settings.json"), "{}\n")
		writeFile(t, f.state("skills/mine/SKILL.md"), "mine\n")
		writeFile(t, f.state(itemsRecord), line+"\n")

		if got := f.itemsStart(t); got.code != int(term.ExitFailure) || !strings.Contains(got.stderr, itemsRecord) {
			t.Errorf("%q: %+v", line, got)
		}

		wantText(t, f.state("settings.json"), "{}\n")
		wantText(t, f.state("skills/mine/SKILL.md"), "mine\n")
	}
}

func TestAnImageWithNoSkillsRefusesTheStart(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	removeTree(t, f.image("skills"))

	if got := f.itemsStart(t); got.code != int(term.ExitFailure) || !strings.Contains(got.stderr, "skills") {
		t.Errorf("%+v", got)
	}
}
