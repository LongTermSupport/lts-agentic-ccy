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

// The pattern's text is pinned: teamchat's notice verb holds the same one, byte for byte (its
// Plan 00019, the reset paragraph), so a change here is a change there, made on purpose and on both
// sides. The two tests pin text, so the accept and refuse cases beside it pin behaviour as well.
func TestTheResetPatternIsTheTextBothSidesHold(t *testing.T) {
	const want = `(?i)^(?:(?:monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thu|friday|fri|saturday|sat|sunday|sun)\s+)?\d{1,2}(?::\d{2})?\s*(?:am|pm)(?:\s*\((?:utc|gmt|bst|cet|cest|est|edt|cst|cdt|mst|mdt|pst|pdt)\))?$|^\d{1,3}\s*(?:hours?|hrs?|minutes?|mins?|days?)(?:\s+\d{1,2}\s*(?:minutes?|mins?))?$`
	if ResetShapeText != want {
		t.Fatalf("the reset pattern changed:\n%s\nteamchat's copy and its test must change with it", ResetShapeText)
	}
}

// TestResetTimeCorpus is the shared corpus: teamchat's notice verb holds the same accept and refuse
// lists in its own test, so the two sides are pinned in behaviour as well as in the pattern text.
func TestResetTimeCorpus(t *testing.T) {
	for _, ok := range []string{
		"3pm", "3pm (UTC)", "Mon 9:00am", "Monday 9am (BST)", "Thurs 10pm (CEST)", "2 hours", "90 minutes",
		"1 hour 30 minutes", "3 days",
	} {
		if !IsResetTime(ok) {
			t.Errorf("%q must be a reset time", ok)
		}
	}

	for _, bad := range []string{
		"", "monxyzabcdefghijklmnop 3pm", "Mon " + strings.Repeat("a", 30) + " 3pm", "(pass)", "3pm (pass)",
		"3pm (Europe)", "3pm (ABCDE)", "Funday 3pm", "3pm tomorrow", "3pm\n", "3pm (UTC)\n", "Mon\n9am", "3\tpm", "3pm\f(UTC)", "3pm\x7f", "3pm\x00",
		"January 5 3pm", "3pm 2026", strings.Repeat("1", 41) + "pm",
	} {
		if IsResetTime(bad) {
			t.Errorf("%q must not be a reset time", bad)
		}
	}
}

func TestOnlyAClosedListOfWeekdaysAndZonesIsATime(t *testing.T) {
	for _, ok := range []string{"3pm", "3pm (UTC)", "Mon 9:00am", "Monday 9am (BST)", "Thurs 10pm (CEST)", "2 hours", "90 minutes", "1 hour 30 minutes", "3 days"} {
		if got := LimitReset(lines("5-hour limit reached ∙ resets " + ok)); got != ok {
			t.Errorf("%q gave %q, want it back", ok, got)
		}
	}

	for _, bad := range []string{
		"monxyzabcdefghijklmnop 3pm",
		"Mon " + strings.Repeat("a", 30) + " 3pm",
		"3pm (pass)",
		"3pm (ABCDE)",
		"3pm (Europe)",
		"Funday 3pm",
		"3pm tomorrow",
	} {
		if got := LimitReset(lines("5-hour limit reached ∙ resets " + bad)); got != "" {
			t.Errorf("%q gave %q: a word the closed lists do not hold must not ride as a time", bad, got)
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
		t.Errorf("a 12-letter zone carried %q: only a zone on the closed list may ride", got)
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
	first, second := Progress(at12), Progress(at12)
	if first != second {
		t.Fatal("the same screen gave two progress texts")
	}
	if got := Progress(lines("Do you want to proceed?")); got != "" {
		t.Fatalf("no box drawn: progress %q, want none", got)
	}
}

// secrets is a corpus of secret-shaped strings: whatever a person types into a dialog or a
// command line puts in a pane. Each is assembled from pieces so that no source line is itself a
// credential for a scanner to flag. A new shape belongs here, not in a one-off test.
func secrets() []string {
	filler := strings.Repeat("Ab1", 12)
	return []string{
		"sk" + "-ant-api03-" + filler,
		"gh" + "p_" + filler,
		"github" + "_pat_11" + filler,
		"AK" + "IA" + strings.Repeat("Z", 16),
		"-----BEGIN " + "OPENSSH PRIVATE" + " KEY-----",
		"https://user:" + "hunter2" + "@example.com/repo.git",
		"pass" + "word: correct-horse",
		"PASS" + "WORD=correct-horse",
		"API" + "_KEY=abc123",
		"export GH" + "_TOKEN=abc123",
		"eyJhbGciOiJIUzI1NiJ9" + "." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0" + "." + "abcdef",
		strings.Repeat("A", 64),
	}
}
