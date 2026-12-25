package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The launcher asks its questions through a few helpers, and each question must be able to
// refuse when nobody can answer it. These tests read the launcher and its libraries as text and
// hold that shape in place, the part of scripts/test-ccy-compose-restore.bash that counts source.

var (
	guardOpener   = regexp.MustCompile(`(^|\s)(el)?if (ccy_nobody_to_ask|ccy_launch_unattended)[^;]*; then$`)
	quickGuard    = regexp.MustCompile(`^\s*ccy_quick_mode$`)
	askedInsideAn = regexp.MustCompile(`(read -rp? *|ccy_read [A-Za-z_][A-Za-z0-9_]* +)"\$\{?CCY_PROMPT_(NETWORK_PRUNE|TOKEN_REPLACE|NETWORK_PICK)`)
	launchAsk     = regexp.MustCompile(`(read -rp? *|ccy_read [A-Za-z_][A-Za-z0-9_]* +)"\$\{?CCY_PROMPT_`)
)

// guardGaps names the lines of the questions that have no guard of their own. A guard is a block
// opener (the line ends in then): a one-line if that sets a flag guards no question, and counting
// it once let it stand in for the next question's own guard.
func guardGaps(lines []string) []int {
	var gaps []int

	guarded := false

	for i, line := range lines {
		if guardOpener.MatchString(line) || quickGuard.MatchString(line) {
			guarded = true
		}

		if askedInsideAn.MatchString(line) {
			continue
		}

		if launchAsk.MatchString(line) {
			if !guarded {
				gaps = append(gaps, i+1)
			}

			guarded = false
		}
	}

	return gaps
}

func claudeYoloFile(t *testing.T, rel ...string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(append([]string{modroot.Dir(t), "files", "var", "local", "claude-yolo"}, rel...)...))
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func libraryText(t *testing.T) string {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "lib"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("no libraries found: %v", err)
	}

	var all strings.Builder

	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".bash") {
			all.WriteString(claudeYoloFile(t, "lib", e.Name()))
		}
	}

	return all.String()
}

func TestComposeEveryCompositeQuestionGoesThroughTheOneAnswerFunction(t *testing.T) {
	t.Parallel()

	launcher := launcherText(t)
	libs := libraryText(t)

	for _, tc := range []struct {
		name  string
		text  string
		needs string
		want  int
	}{
		{"no compose question is read directly any more", launcher + libs, `read -rp "$CCY_PROMPT_COMPOSE_START`, 0},
		{"the launcher's own two compose questions use the answer function", launcher, "ccy_compose_answer ", 2},
		{"each of them notes started for the record", launcher, "ccy_compose_outcome_set started", 2},
		{"each of them notes declined for the record", launcher, "ccy_compose_outcome_set declined", 2},
		{"--compose is parsed", launcher, `"$arg" = "--compose"`, 1},
		{"--compose is in the help", launcher, "\n  --compose start|skip|ask", 1},
		{"the GitHub 443 question is read in one place", claudeYoloFile(t, "lib", "ssh-handling.bash"), `read -rp "$CCY_PROMPT_GITHUB_443`, 1},
		{"and asked only through ccy_github_443_answer", claudeYoloFile(t, "lib", "ssh-handling.bash"), "if ccy_github_443_answer; then", 1},
		{
			"the old-session-directories question honours --headless before the parse", launcher,
			`if ccy_nobody_to_ask || ccy_args_headless "$@" || [ -n "${CCY_SESSION_RESTORE:-}" ]; then`, 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.Count(tc.text, tc.needs); got != tc.want {
				t.Errorf("%q appears %d times, want %d", tc.needs, got, tc.want)
			}
		})
	}
}

func TestComposeTheDebugChooserIsRefusedBeforeItIsShown(t *testing.T) {
	t.Parallel()

	launcher := launcherText(t)

	guard := strings.Index(launcher, `SHOW_DEBUG_CHOOSER" = true ] && ccy_nobody_to_ask`)
	chooser := strings.Index(launcher, "Enter layer numbers")

	if guard < 0 || chooser < 0 || guard > chooser {
		t.Errorf("the --debug chooser's guard is at %d and its question at %d: the guard must come first", guard, chooser)
	}
}

func TestComposeEveryLauncherQuestionHasAGuardOfItsOwn(t *testing.T) {
	t.Parallel()

	lines := strings.Split(launcherText(t), "\n")

	if gaps := guardGaps(lines); len(gaps) != 0 {
		t.Fatalf("launcher questions with no guard of their own, at lines %v", gaps)
	}

	var guardLines []int

	for i, line := range lines {
		if strings.HasSuffix(line, "if ccy_nobody_to_ask; then") || strings.HasSuffix(line, "if ccy_launch_unattended; then") {
			guardLines = append(guardLines, i)
		}
	}

	if len(guardLines) < 10 {
		t.Fatalf("only %d guard blocks: at least ten were meant to be there", len(guardLines))
	}

	for _, g := range guardLines {
		t.Run("without the guard at line "+strconv.Itoa(g+1), func(t *testing.T) {
			// The guard line and the three after it go: the test, the refusal, the exit, the fi.
			without := append(append([]string{}, lines[:g]...), lines[min(g+4, len(lines)):]...)
			if len(guardGaps(without)) == 0 {
				t.Errorf("the check did not notice the guard at line %d go missing", g+1)
			}
		})
	}
}

func TestComposeAOneLineFlagSettingIfIsNotTakenForTheNextQuestionsGuard(t *testing.T) {
	t.Parallel()

	lines := []string{
		"if ccy_launch_unattended; then f=true; else f=false; fi",
		`read -rp "$CCY_PROMPT_X " a`,
	}

	if got := guardGaps(lines); len(got) != 1 || got[0] != 2 {
		t.Errorf("the unguarded question is at line 2, the check named %v", got)
	}
}
