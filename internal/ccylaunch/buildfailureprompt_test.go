package ccylaunch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// promptCall sources the real library and calls one of its functions with the words given.
const promptCall = `source "$1" || exit 90
shift
"$@"
`

// buildLog is a build log of lines numbered 1 to n.
func buildLog(t *testing.T, n int) string {
	t.Helper()

	var text strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&text, "build line %d\n", i)
	}

	log := filepath.Join(t.TempDir(), "build.log")
	if err := rootfs.WriteFile(log, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	return log
}

// promptLibrary is the library's path, read once through fileText so that the Go test cache sees the
// file: the library is only sourced inside a bash child, which the cache does not track, and an edit
// to it would otherwise leave a cached pass standing.
func promptLibrary(t *testing.T) string {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "build-failure-prompt.bash")
	if fileText(t, lib) == "" {
		t.Fatalf("%s is empty", lib)
	}

	return lib
}

func buildFailurePrompt(t *testing.T, log, teams string) bashResult {
	t.Helper()

	return runBash(t, promptCall, promptLibrary(t), "ccy_build_failure_prompt", log, teams)
}

func mustHold(t *testing.T, what, text string, wanted ...string) {
	t.Helper()

	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("%s: no %q in:\n%s", what, want, text)
		}
	}
}

func mustNotHold(t *testing.T, what, text string, unwanted ...string) {
	t.Helper()

	for _, no := range unwanted {
		if strings.Contains(text, no) {
			t.Errorf("%s: %q is in:\n%s", what, no, text)
		}
	}
}

// When a project's Dockerfile fails to build, ccy starts the session on its base image with a
// diagnostic first prompt: it names the Dockerfile, gives the host path of the log, carries the last
// 50 lines of it and not the older ones, and says to re-run ccy after the fix.
func TestTheBuildFailurePromptCarriesTheEvidence(t *testing.T) {
	t.Parallel()

	log := buildLog(t, 60)

	got := buildFailurePrompt(t, log, "")
	if got.code != 0 {
		t.Fatalf("exit %d: %s", got.code, got.stderr)
	}

	mustHold(t, "the prompt", got.stdout,
		".claude/ccy/Dockerfile failed to build",
		"Full build log, on the host (this container cannot read it): "+log,
		"build line 60\n", "build line 11\n", "re-run: ccy")
	mustNotHold(t, "the prompt", got.stdout, "build line 10\n")

	if n := strings.Count(got.stdout, "build line "); n != 50 {
		t.Errorf("the prompt carries %d log lines, want the last 50", n)
	}
}

func TestAShortBuildLogIsCarriedWhole(t *testing.T) {
	t.Parallel()

	got := buildFailurePrompt(t, buildLog(t, 3), "")

	mustHold(t, "the prompt", got.stdout, "build line 1\n", "build line 2\n", "build line 3\n")
}

// A seat with no team is told nothing about teams.
func TestASeatWithNoTeamIsToldNothingAboutTeams(t *testing.T) {
	t.Parallel()

	got := buildFailurePrompt(t, buildLog(t, 60), "")

	mustNotHold(t, "the prompt", got.stdout, "coordinator", "seat of team", "teamchat")
}

// A team seat started on the fallback image once joined its team silently, without the project's
// tools: its prompt now says that it does, why, and that it tells its coordinator before any work.
func TestATeamSeatIsToldItRunsWithoutTheProjectsToolsAndToSaySoFirst(t *testing.T) {
	t.Parallel()

	got := buildFailurePrompt(t, buildLog(t, 60), "alpha,beta")

	mustHold(t, "the prompt", got.stdout,
		"build line 60\n",
		"seat of team(s) alpha,beta",
		"ccy's base image",
		"without this project's tools",
		"because the project's image failed to build",
		"Tell your coordinator before you take any work",
		"teamchat say --to-coordinator",
		"what you cannot do")
}

// A launch that skipped the project image (--disable-custom-docker) says so too, with its reason.
func TestALaunchThatSkippedTheProjectImageTellsItsTeamSeatWhy(t *testing.T) {
	t.Parallel()

	lib := promptLibrary(t)

	got := runBash(t, promptCall, lib, "ccy_base_image_team_note", "alpha", "the launch said --disable-custom-docker")

	mustHold(t, "the note", got.stdout,
		"without this project's tools", "because the launch said --disable-custom-docker",
		"Tell your coordinator before you take any work")

	none := runBash(t, promptCall, lib, "ccy_base_image_team_note", "", "any")
	if none.code != 0 || none.stdout != "" {
		t.Errorf("with no teams: exit %d, stdout %q, want nothing", none.code, none.stdout)
	}
}

// A prompt with no evidence would send the agent guessing: a log that cannot be read refuses it,
// printing nothing on stdout and naming the log on stderr.
func TestALogThatCannotBeReadIsRefusedAndNothingIsPrinted(t *testing.T) {
	t.Parallel()

	absent := filepath.Join(t.TempDir(), "absent.log")

	got := buildFailurePrompt(t, absent, "alpha")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "the build log "+absent+" cannot be read") {
		t.Fatalf("an absent log: exit %d, stdout %q, stderr %q", got.code, got.stdout, got.stderr)
	}

	folder := filepath.Join(t.TempDir(), "build.log")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}

	got = buildFailurePrompt(t, folder, "alpha")
	if got.code != 1 || got.stdout != "" {
		t.Fatalf("a log that is a folder: exit %d, stdout %q, want a refusal with nothing printed", got.code, got.stdout)
	}
}
