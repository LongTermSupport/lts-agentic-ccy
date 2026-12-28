package restore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen/screentest"
)

func TestVerdictGoldenCases(t *testing.T) {
	ended := "ccy exited with status 1. " + screen.EndedText
	none := GoingOutcome{}
	started := GoingOutcome{Kind: OutcomeStarted}
	setting := GoingOutcome{Kind: OutcomeSettingGoing}
	cases := []struct {
		name      string
		prefix    string
		live      bool
		screen    string
		container ContainerState
		going     GoingOutcome
		want      string
	}{
		{"not live", "ccy", false, "", ContainerUp, none, "DEAD session-not-running"},
		{"trampoline hold line", "ccy", true, "...\n" + ended + "\n\n", ContainerUp, none, "DEAD launcher-exited"},
		{"unattended stop: record kept, not started", "ccy", true, "...\nccy " + screen.UnattendedStopText + " " + screen.EndedText + "\n\n", ContainerNone, none, "NOT-STARTED unattended-stop"},
		{"unattended stop outranks set-going", "ccy", true, "ccy " + screen.UnattendedStopText + " " + screen.EndedText, ContainerNone, setting, "NOT-STARTED unattended-stop"},
		{"quick launch", "ccy", true, "Found previous launch configuration\nUse same configuration? [Y/n] \n\n\n", ContainerNone, none, "WAITING-AT-PROMPT quick-launch"},
		{"token chooser with a count after", "cc", true, "Select token [0-2]: ", ContainerNone, none, "WAITING-AT-PROMPT token-select"},
		{"ssh passphrase with key after", "ccy", true, "Enter passphrase for /k/id_ed25519: ", ContainerNone, none, "WAITING-AT-PROMPT ssh-passphrase"},
		{"ssh key menu", "ccy", true, "SSH Key Selection for Claude YOLO\n  1) id_one\nSelect SSH key [0-1, a] (default: 1): ", ContainerNone, none, "WAITING-AT-PROMPT ssh-key"},
		{"running container menu, indented", "ccy", true, "  Choice [c/s/m/q]: ", ContainerStarting, none, "WAITING-AT-PROMPT existing-containers"},
		{"a prompt higher up does not count", "ccy", true, "Select token [0-2]: 1\n" + screentest.Ready, ContainerUp, none, "OK"},
		{"ccy with no container is starting", "ccy", true, "Building image...", ContainerNone, none, "STARTING"},
		{"ccy with client but no listed container", "ccy", true, "", ContainerStarting, none, "STARTING"},
		{"ccy with container up", "ccy", true, screentest.Ready, ContainerUp, none, "OK"},
		{"cc past its prompts", "cc", true, screentest.Ready, ContainerNone, none, "OK"},
		{"a dialog nobody taught the reader waits", "cc", true, "Do you want to proceed?\n❯ 1. Yes\n  2. No\n", ContainerNone, none, "WAITING-AT-PROMPT not-a-normal-screen"},
		{"the usage-limit screen waits", "cc", true, "5-hour limit reached ∙ resets 3pm (UTC)\n", ContainerNone, none, "WAITING-AT-PROMPT usage-limit"},
		{"unknown launcher", "zz", true, "", ContainerUp, none, "DEAD unknown-launcher-zz"},
		{"set going and taken", "ccy", true, screentest.Ready, ContainerUp, started, "OK"},
		{"not yet set going", "cc", true, screentest.Ready, ContainerNone, setting, "SETTING-GOING"},
		{"left alone", "ccy", true, screentest.Ready, ContainerUp, GoingOutcome{OutcomeFailed, "busy-before-set-going"}, "NOT-SET-GOING busy-before-set-going"},
		// lts-agentic-ccy#224: set-going recorded that it gave up on a prompt that had not drawn (or
		// a build that had not ended); the screen is read again, and what it shows now is reported.
		{"gave up on a prompt, which is now working", "ccy", true, "✻ Thinking… (3s · esc to interrupt)\n" + screentest.Ready, ContainerUp, GoingOutcome{OutcomeFailed, "prompt-not-drawn-after-1200s"}, "OK"},
		{"gave up on a build, which is now working", "ccy", true, "✻ Thinking… (3s · esc to interrupt)\n" + screentest.Ready, ContainerUp, GoingOutcome{OutcomeFailed, "image-build-running-after-1200s"}, "OK"},
		{"gave up on a prompt, which has drawn since", "ccy", true, screentest.Ready, ContainerUp, GoingOutcome{OutcomeFailed, "prompt-not-drawn-after-1200s"}, "NOT-SET-GOING prompt-drawn-after-1200s"},
		{"gave up on a prompt that still has not drawn", "ccy", true, "STEP 3/12: RUN x\n", ContainerUp, GoingOutcome{OutcomeFailed, "prompt-not-drawn-after-1200s"}, "NOT-SET-GOING prompt-not-drawn-after-1200s"},
		{"another fault is not re-read", "ccy", true, "✻ Thinking… (3s · esc to interrupt)\n" + screentest.Ready, ContainerUp, GoingOutcome{OutcomeFailed, "send-failed"}, "NOT-SET-GOING send-failed"},
		{"starting outranks setting-going", "ccy", true, "", ContainerStarting, setting, "STARTING"},
		{"prompt outranks not-set-going", "cc", true, "Select token [0-2]: ", ContainerNone, GoingOutcome{OutcomeFailed, "waiting-at-prompt-token-select-after-1200s"}, "WAITING-AT-PROMPT token-select"},
		{"blank trailing lines with whitespace", "ccy", true, "Select token [0-2]: \n   \n\t\n", ContainerNone, none, "WAITING-AT-PROMPT token-select"},
		{"empty screen is ok for cc", "cc", true, "", ContainerNone, none, "OK"},
		{"a banner with no prompt drawn yet is not settled; verify-restore --wait polls until it is", "cc", true, "╭────────────────────╮\n│ ✻ Welcome to Claude Code! │\n╰────────────────────╯\n\n", ContainerNone, none, "WAITING-AT-PROMPT not-a-normal-screen"},
		{"a restored pane still resuming is not settled either", "ccy", true, "Claude Code v2.1.0\nResuming conversation…\n", ContainerUp, none, "WAITING-AT-PROMPT not-a-normal-screen"},
	}
	for _, c := range cases {
		got := Settled(Judge(c.prefix, c.live, c.screen, c.container, c.going), c.screen)
		if got.String() != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got.String(), c.want)
		}
	}
}

// A claude that ran and ended in error leaves its input box on the screen above the trampoline's
// line, so the box must not make the pane read as a session still working.
func TestAHeldPaneWithClaudesScreenAboveReadsAsEnded(t *testing.T) {
	pane := screentest.Ready + "\nccy exited with status 1. " + screen.EndedText + "\n"
	if got := screen.ClaudeState(pane); got != screen.Ready {
		t.Fatalf("the fixture's box reads %q, so there is no claude screen above the line", got)
	}
	for _, prefix := range []string{"ccy", "cc"} {
		got := Judge(prefix, true, pane, ContainerUp, GoingOutcome{})
		if got.String() != "DEAD launcher-exited" || !got.Ended() {
			t.Errorf("%s: got %q", prefix, got)
		}
	}
	if got := screen.Classify(pane); got != screen.Ended {
		t.Errorf("Classify = %q, want %q", got, screen.Ended)
	}
}

// Ended is a pane held on the trampoline's line, whichever way the launcher returned.
func TestEndedIsAHeldPane(t *testing.T) {
	for v, want := range map[Verdict]bool{
		{StateDead, DetailLauncherExited}:        true,
		{StateNotStarted, DetailUnattendedStop}:  true,
		{StateDead, "session-not-running"}:       false,
		{StateNotStarted, "directory-gone"}:      false,
		{StateWaitingAtPrompt, "token-select"}:   false,
		{State: StateOK}:                         false,
		{StateNotSetGoing, DetailLauncherExited}: false,
	} {
		if got := v.Ended(); got != want {
			t.Errorf("%s: Ended %v, want %v", v, got, want)
		}
	}
}

// A session restored with --resume sits at Claude Code's conversation picker: claude runs
// and the container is up, but nobody is there to choose a conversation (fedora-desktop#86).
func TestASessionAtTheConversationPickerIsWaitingNotOK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "screen", "testdata", "picker-80.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		prefix    string
		container ContainerState
	}{{"ccy", ContainerUp}, {"cc", ContainerNone}} {
		got := Judge(c.prefix, true, string(raw), c.container, GoingOutcome{Kind: OutcomeStarted})
		if got.String() != "WAITING-AT-PROMPT thread-picker" {
			t.Errorf("%s: got %q", c.prefix, got.String())
		}
	}
	if got := Judge("ccy", true, string(raw), ContainerUp, GoingOutcome{}); got.String() != "WAITING-AT-PROMPT thread-picker" {
		t.Errorf("found running: got %q", got.String())
	}
	if got := Judge("ccy", false, string(raw), ContainerUp, GoingOutcome{}); got.String() != "DEAD session-not-running" {
		t.Errorf("not live: got %q", got.String())
	}
}

// fedora-desktop#108: a session the restore never started is NOT-STARTED with why, whatever
// tmux says about its name: a session of that name started by hand later is not the restore's.
func TestASessionTheRestoreNeverStartedIsNotStarted(t *testing.T) {
	never := GoingOutcome{OutcomeNotStarted, "no-conversation"}
	for _, c := range []struct {
		prefix string
		live   bool
	}{{"ccy", false}, {"ccy", true}, {"cc", false}, {"", false}} {
		if got := Judge(c.prefix, c.live, screentest.Ready, ContainerUp, never).String(); got != "NOT-STARTED no-conversation" {
			t.Errorf("%+v: got %q", c, got)
		}
	}
	if got := goingVerdict(never, "").String(); got != "NOT-STARTED no-conversation" {
		t.Errorf("goingVerdict: got %q", got)
	}
}

func TestVerdictStringRendersStateAndOptionalDetail(t *testing.T) {
	if got := (Verdict{State: StateOK}).String(); got != "OK" {
		t.Fatalf("got %q", got)
	}
	if got := (Verdict{State: StateDead, Detail: "x"}).String(); got != "DEAD x" {
		t.Fatalf("got %q", got)
	}
}

func TestGoingStateGoldenCases(t *testing.T) {
	failed := func(detail string) GoingOutcome { return GoingOutcome{OutcomeFailed, detail} }
	cases := []struct {
		name   string
		going  Going
		at     int64
		detail string
		now    int64
		window int64
		took   Took
		want   GoingOutcome
	}{
		{"found running", GoingNone, 0, "", 100, 120, TookNA, GoingOutcome{Kind: OutcomeNone}},
		{"pending", GoingPending, 0, "", 100, 120, TookNA, GoingOutcome{Kind: OutcomeSettingGoing}},
		{"left alone with reason", GoingUntouched, 0, "no-transcript", 100, 120, TookNA, failed("no-transcript")},
		{"left alone with no reason", GoingUntouched, 0, "", 100, 120, TookNA, failed("no-reason-recorded")},
		{"compact taken", GoingCompact, 100, "300000", 105, 120, TookYes, GoingOutcome{Kind: OutcomeStarted}},
		{"compact inside window", GoingCompact, 100, "300000", 219, 120, TookNo, GoingOutcome{Kind: OutcomeSettingGoing}},
		{"compact past window", GoingCompact, 100, "300000", 220, 120, TookNo, failed("compact-not-started")},
		{"continue past window", GoingContinue, 100, "5000", 400, 120, TookNo, failed("continue-not-started")},
		{"compacting, taken", GoingCompacting, 100, "300000", 9999, 120, TookYes, GoingOutcome{Kind: OutcomeSettingGoing}},
		{"compacting, never taken", GoingCompacting, 100, "300000", 220, 120, TookNo, failed("compact-not-started")},
		{"compacting, inside window", GoingCompacting, 100, "300000", 219, 120, TookNo, GoingOutcome{Kind: OutcomeSettingGoing}},
		{"unknown going", Going("keep"), 0, "", 1, 1, TookNA, failed("unknown-going-keep")},
		{"never started", GoingNotStarted, 0, "no-conversation", 100, 120, TookNA, GoingOutcome{OutcomeNotStarted, "no-conversation"}},
		{"never started, no reason", GoingNotStarted, 0, "", 100, 120, TookNA, GoingOutcome{OutcomeNotStarted, "no-reason-recorded"}},
	}
	for _, c := range cases {
		if got := GoingState(c.going, c.at, c.detail, c.now, c.window, c.took); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// The outcome renders as the going word the bash restore library speaks, the form the
// parity suites know.
func TestGoingOutcomeStringIsTheBashWord(t *testing.T) {
	cases := map[GoingOutcome]string{
		{Kind: OutcomeNone}:                    "-",
		{Kind: OutcomeSettingGoing}:            "setting-going",
		{Kind: OutcomeStarted}:                 "started",
		{OutcomeFailed, "compact-not-started"}: "failed:compact-not-started",
		{OutcomeNotStarted, "directory-gone"}:  "not-started:directory-gone",
	}
	for outcome, want := range cases {
		if got := outcome.String(); got != want {
			t.Errorf("%+v: got %q, want %q", outcome, got, want)
		}
	}
}

// Claude Code still asking whether to turn on Code Mode, after ccy recorded the answer, means the
// keys it records were renamed by an update: the session is waiting, the verdict names the version.
func TestASessionAtTheCodeModeConfirmationIsWaitingAndNamesTheVersion(t *testing.T) {
	pane := " ▐▛███▜▌   Claude Code v2.1.337\n\n  Code Mode (experimental)\n\n  ❯ 1. No, start without it\n    2. Yes, turn on Code Mode\n"

	if got := Judge("ccy", true, pane, ContainerUp, GoingOutcome{}); got.String() != "WAITING-AT-PROMPT code-mode-confirmation@2.1.337" {
		t.Errorf("Judge = %q, want it waiting at the Code Mode confirmation, naming the version", got)
	}

	noVersion := "  Code Mode (experimental)\n\n  ❯ 1. No, start without it\n    2. Yes, turn on Code Mode\n"
	if got := Judge("ccy", true, noVersion, ContainerUp, GoingOutcome{}); got.String() != "WAITING-AT-PROMPT code-mode-confirmation" {
		t.Errorf("Judge with no banner = %q", got)
	}
}
