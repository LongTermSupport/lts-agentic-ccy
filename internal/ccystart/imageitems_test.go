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

	got := f.mustStart(t)

	wantGone(t, f.state("skills/old"))
	wantGone(t, f.state("skills/browsing/extra.md"))
	wantText(t, f.state("skills/browsing/SKILL.md"), "newer\n")
	wantText(t, f.state("skills/mine/SKILL.md"), "mine\n")

	if !strings.Contains(got.stderr, "skills/old") {
		t.Errorf("the removal is not said: %q", got.stderr)
	}
}

const (
	pluginCopy     = pluginItem + "/plugin.json"
	shippedPlugin  = "{}\n"
	pluginCopyHome = "plugins/phpantom-lsp"
)

// A session is handed its language-server plugins by the start program, so the state directory
// holds no copy.
func TestAStartInstallsNoPluginFile(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.mustStart(t)

	wantGone(t, f.state("plugins"))
}

// A copy an earlier start installed goes, whether a record names it or it is older than the
// record; one somebody has changed stays.
func TestAnEarlierPluginCopyIsRemovedUnlessItWasChanged(t *testing.T) {
	t.Parallel()

	for name, recorded := range map[string]bool{"recorded": true, "unrecorded": false} {
		for text, stays := range map[string]bool{shippedPlugin: false, "{\"mine\":1}\n": true} {
			f := newFixture(t)
			writeFile(t, f.state(pluginCopy), text)

			if recorded {
				writeFile(t, f.state(itemsRecord), digestOf([]byte(shippedPlugin))+"  "+pluginCopy+"\n")
			}

			f.mustStart(t)
			f.mustStart(t)

			if stays {
				wantText(t, f.state(pluginCopy), text)

				continue
			}

			t.Log(name)
			wantGone(t, f.state(pluginCopyHome))
		}
	}
}

// A recorded copy goes when it holds what was recorded, whether this image's manifest says
// something else or it ships none.
func TestARecordedPluginCopyGoesOnAnImageWithoutItsText(t *testing.T) {
	t.Parallel()

	for _, shipsOne := range []bool{true, false} {
		f := newFixture(t)
		writeFile(t, f.state(pluginCopy), "{\"old\":1}\n")
		writeFile(t, f.state(itemsRecord), digestOf([]byte("{\"old\":1}\n"))+"  "+pluginCopy+"\n")

		if !shipsOne {
			removeTree(t, f.image(pluginItem))
		}

		f.mustStart(t)

		wantGone(t, f.state(pluginCopyHome))
	}
}

// An unrecorded copy is not reached through a link.
func TestAnEarlierPluginCopyIsNotRemovedThroughALink(t *testing.T) {
	t.Parallel()

	for _, at := range []string{"plugins", pluginCopyHome, pluginItem} {
		f := newFixture(t)
		outside := filepath.Join(f.dir, "outside")
		rest := strings.TrimPrefix(strings.TrimPrefix(pluginCopy, at), "/")
		writeFile(t, filepath.Join(outside, rest), shippedPlugin)
		linkAt(t, outside, f.state(at))

		f.mustStart(t)

		wantText(t, filepath.Join(outside, rest), shippedPlugin)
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

	f = newFixture(t)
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

func linkAt(t *testing.T, target, at string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(target, at); err != nil {
		t.Fatal(err)
	}
}

// Whatever the record says, a file the start did not put there stays.
func TestARecordNeverRemovesWhatTheUserPutThere(t *testing.T) {
	t.Parallel()

	noDigest := strings.Repeat("0", 64) + "  "
	for _, line := range []string{
		"skills/", "skills/mine", "skills/mine/SKILL.md",
		noDigest + "skills/", noDigest + "skills/mine", noDigest + "skills/mine/SKILL.md",
		noDigest + "settings.json", noDigest + "skills/../settings.json", noDigest + "/etc/hostname",
	} {
		f := newFixture(t)
		writeFile(t, f.state("settings.json"), "{}\n")
		writeFile(t, f.state("skills/mine/SKILL.md"), "mine\n")
		writeFile(t, f.state(itemsRecord), line+"\n")

		f.itemsStart(t)

		wantText(t, f.state("settings.json"), "{}\n")
		wantText(t, f.state("skills/mine/SKILL.md"), "mine\n")
	}
}

func TestNothingIsRemovedThroughALink(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.image("skills/old/SKILL.md"), "old\n")
	f.mustStart(t)

	// The directory the item was installed in now leads somewhere else, to a file with the same
	// text.
	removeTree(t, f.state("skills/old"))
	writeFile(t, f.state("projects/SKILL.md"), "old\n")
	linkAt(t, "../projects", f.state("skills/old"))
	removeTree(t, f.image("skills/old"))
	f.mustStart(t)

	wantText(t, f.state("projects/SKILL.md"), "old\n")
}

func TestARecordCannotReachAnotherDirectoryThroughALink(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.state("projects/transcript"), "kept\n")
	linkAt(t, ".", f.state("skills"))
	writeFile(t, f.state(itemsRecord), "skills/projects\n")

	f.itemsStart(t)

	wantText(t, f.state("projects/transcript"), "kept\n")
}

func TestNothingIsWrittenThroughALinkBelowTheSkillsDirectory(t *testing.T) {
	t.Parallel()

	for _, at := range []string{"skills/browsing"} {
		f := newFixture(t)
		outside := filepath.Join(f.dir, "outside")
		writeFile(t, filepath.Join(outside, ".keep"), "")
		linkAt(t, outside, f.state(at))

		got := f.mustStart(t)

		for _, written := range []string{"SKILL.md", "plugin.json", ".claude-plugin", "phpantom-lsp"} {
			wantGone(t, filepath.Join(outside, written))
		}

		if !strings.Contains(got.stderr, "left untouched") {
			t.Errorf("%s: what was not installed is not said: %q", at, got.stderr)
		}
	}
}

// A true digest is not enough: only a file inside an image item is ever removed.
func TestARecordWithATrueDigestStillNamesOnlyImageItems(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"settings.json", "skills/../settings.json", "plugins/../settings.json"} {
		f := newFixture(t)
		writeFile(t, f.state("settings.json"), "{}\n")
		writeFile(t, f.state("skills/mine/SKILL.md"), "mine\n")
		writeFile(t, f.state("plugins/mine"), "mine\n")
		writeFile(t, f.state(itemsRecord), digestOf([]byte("{}\n"))+"  "+name+"\n")

		if got := f.itemsStart(t); got.code != int(term.ExitFailure) {
			t.Errorf("%q: %+v", name, got)
		}

		wantText(t, f.state("settings.json"), "{}\n")
	}
}

func TestTheUsersFilesBesideTheImagesStay(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.state("skills/browsing/notes.md"), "notes\n")
	f.mustStart(t)
	f.mustStart(t)

	wantText(t, f.state("skills/browsing/notes.md"), "notes\n")
	wantText(t, f.state("skills/browsing/SKILL.md"), "browsing\n")
}

func TestAnInstalledFileTheUserChangedStaysWhenTheImageDropsIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.mustStart(t, "CCY_CHILD_CLAUDE", "1")
	writeFile(t, f.state("skills/child-claude/SKILL.md"), "rewritten\n")
	f.mustStart(t)

	wantText(t, f.state("skills/child-claude/SKILL.md"), "rewritten\n")
}

func TestALinkedSkillsDirectoryStillStarts(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	elsewhere := filepath.Join(f.dir, "elsewhere")
	writeFile(t, filepath.Join(elsewhere, "mine/SKILL.md"), "mine\n")
	linkAt(t, elsewhere, f.state("skills"))
	f.mustStart(t)

	wantText(t, filepath.Join(elsewhere, "browsing/SKILL.md"), "browsing\n")
	wantText(t, filepath.Join(elsewhere, "mine/SKILL.md"), "mine\n")
}

func TestAFileWhereTheChildClaudeSkillWouldBeIsLeftWithTheModeOff(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.state("skills/child-claude"), "a file\n")
	f.mustStart(t)

	wantText(t, f.state("skills/child-claude"), "a file\n")
}

func TestASkillWithASpaceInItsNameStartsTwice(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.image("skills/two words/SKILL.md"), "two\n")
	f.mustStart(t)
	f.mustStart(t)

	wantText(t, f.state("skills/two words/SKILL.md"), "two\n")
}

// What a start installed before it failed is recorded, so a later image can still remove it.
func TestAFailedInstallRecordsWhatItMayHaveInstalled(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, f.image("skills/zz/SKILL.md"), "zz\n")
	writeFile(t, f.state("skills/zz"), "a file\n")

	if got := f.itemsStart(t); got.code != int(term.ExitFailure) {
		t.Fatalf("%+v", got)
	}

	record, err := os.ReadFile(filepath.Clean(f.state(itemsRecord)))
	if err != nil || !strings.Contains(string(record), "skills/browsing/SKILL.md") {
		t.Errorf("record %q: %v", record, err)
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
