package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The abnormal fixtures (ask-dialog, permission-prompt, usage-limit) are written from the
// screens' described layout, not captured from a live Claude Code; a real capture replaces one
// when it is taken. An unknown layout is Abnormal either way, which is the point of Classify.
func TestClassifyNormalAndAbnormalGoldens(t *testing.T) {
	cases := []struct {
		name string
		want Class
	}{
		{"idle-cc-2.1.331.txt", Normal},
		{"idle-new-layout.txt", Normal},
		{"mid-turn-cc-2.1.331.txt", Normal},
		{"mid-turn-hint-below.txt", Normal},
		{"mid-turn-typed-ahead.txt", Normal},
		{"held-for-review.txt", Normal},
		{"picker-80.txt", Abnormal},
		{"ask-dialog.txt", Abnormal},
		{"permission-prompt.txt", Abnormal},
		{"usage-limit.txt", UsageLimit},
	}
	for _, c := range cases {
		raw, err := os.ReadFile(filepath.Clean(filepath.Join("testdata", c.name)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := Classify(string(raw)); got != c.want {
			t.Errorf("%s: Classify = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestClassifyPrecedenceNamesTheScreensThatAreNotStuck(t *testing.T) {
	cases := []struct {
		name string
		pane string
		want Class
	}{
		{"an ended session's held line", lines("launcher stopped", EndedText), Ended},
		{"an ended line over a drawn box still reads ended", lines(rule, "❯ ", rule, EndedText), Ended},
		{"a launcher prompt on the last line", lines("Starting", "Use same configuration? [Y/n]"), LauncherPrompt},
		{"a launcher prompt quoted above a drawn box is not the last line", lines("Use same configuration? [Y/n]", rule, "❯ ", rule), Normal},
	}
	for _, c := range cases {
		if got := Classify(c.pane); got != c.want {
			t.Errorf("%s: Classify = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestClassifyAScreenNobodyHasSeenIsAbnormal(t *testing.T) {
	for name, pane := range map[string]string{
		"a layout no rule knows": lines("Claude Code needs a thing from you", "", "  [a] allow  [d] deny"),
		"launcher output":        "Building image...\n> ",
		"empty":                  "",
	} {
		if got := Classify(pane); got != Abnormal {
			t.Errorf("%s: Classify = %q, want %q", name, got, Abnormal)
		}
	}
}

func TestClassifyALimitNoticeInTheConversationIsNotTheLimitScreen(t *testing.T) {
	pane := lines("● the 5-hour limit reached notice is quoted here", "", rule, "❯ ", rule)
	if got := Classify(pane); got != Normal {
		t.Fatalf("Classify = %q, want %q: a drawn input box is a normal screen", got, Normal)
	}
}

func TestLimitResetNamesTheTimeTheScreenShows(t *testing.T) {
	cases := []struct {
		name string
		pane string
		want string
	}{
		{"a time and a zone", lines("5-hour limit reached ∙ resets 3pm (UTC)"), "3pm (UTC)"},
		{"in a span", lines("Usage limit reached. Your limit resets in 2 hours"), "2 hours"},
		{"at a time", lines("You've hit your weekly limit · resets at Mon 9:00am"), "Mon 9:00am"},
		{"limit with no reset shown", lines("5-hour limit reached"), ""},
		{"not a limit screen", lines("Do you want to proceed?"), ""},
	}
	for _, c := range cases {
		if got := LimitReset(c.pane); got != c.want {
			t.Errorf("%s: LimitReset = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLimitResetIsOnlyEverATimeFromTheLimitLine(t *testing.T) {
	for _, secret := range secrets() {
		for name, pane := range map[string]string{
			"another line of the pane": lines("5-hour limit reached", "The build resets "+secret+" tomorrow"),
			"the limit line itself":    lines("5-hour limit reached ∙ resets " + secret),
			"the line after":           lines("5-hour limit reached", "Your limit resets "+secret),
		} {
			if got := LimitReset(pane); got != "" {
				t.Errorf("%s with %q: LimitReset = %q, want nothing: only a time is a reset", name, secret, got)
			}
		}
	}
	if got := LimitReset(lines("a quoted line: it resets 3pm (UTC)", "5-hour limit reached")); got != "" {
		t.Errorf("a line before the limit line gave %q", got)
	}
	if got := LimitReset(lines("5-hour limit reached", "Your limit resets 3pm (UTC)")); got != "3pm (UTC)" {
		t.Errorf("the line after the limit line gave %q, want its time", got)
	}
	if got := LimitReset(lines("5-hour limit reached ∙ resets 3pm (" + strings.Repeat("Z", 12) + ")")); got != "" {
		t.Errorf("a 12-letter zone carried %q: only a zone of 3 to 5 letters may ride", got)
	}
	long := "5-hour limit reached ∙ resets 3pm (" + strings.Repeat("Z", 60) + ")"
	if got := LimitReset(lines(long)); got != "" {
		t.Errorf("an over-long reset gave %q", got)
	}
}

func TestLauncherExitedNeedsTheExitLineAndTheHeldLine(t *testing.T) {
	cases := []struct {
		name string
		pane string
		want bool
	}{
		{"a launcher that failed", lines("ccy exited with status 1. " + EndedText), true},
		{"the held line alone", lines(EndedText), false},
		{"an exit line with no held line", lines("ccy exited with status 1."), false},
		{"a drawn box", lines("❯ "), false},
	}
	for _, c := range cases {
		if got := LauncherExited(c.pane); got != c.want {
			t.Errorf("%s: LauncherExited = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestProgressIsTheTextAboveTheBoxAndChangesWithTheTimer(t *testing.T) {
	at12 := lines("✻ Working… (12s · esc to interrupt)", "", rule, "❯ ", rule)
	at32 := lines("✻ Working… (32s · esc to interrupt)", "", rule, "❯ ", rule)
	if Progress(at12) == "" || Progress(at12) == Progress(at32) {
		t.Fatalf("progress %q and %q must be set and differ", Progress(at12), Progress(at32))
	}
	if Progress(at12) != Progress(at12) {
		t.Fatal("the same screen gave two progress texts")
	}
	if got := Progress(lines("Do you want to proceed?")); got != "" {
		t.Fatalf("no box drawn: progress %q, want none", got)
	}
}
