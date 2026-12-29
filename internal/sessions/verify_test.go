package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen/screentest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// verifyHost scripts the host for verify-restore: ccy-a runs a container (a_yolo_1) that is up,
// cc-c runs on the host, and the other sessions have no pane.
func verifyHost(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "0"
	h.tmuxOut("list-panes", "ccy-a 100\ncc-c 300\nccy-b 200\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte(strings.Join([]string{
		"100 1 bash -c trampoline", "101 100 /var/local/claude-yolo/claude-yolo",
		"102 101 podman run --rm -it --name a_yolo_1 claude-yolo:latest",
		"200 1 bash -c trampoline", "300 1 bash -c trampoline",
	}, "\n") + "\n")})
	h.fake.On([]string{"podman", "ps"}, execx.Result{Stdout: []byte("a_yolo_1\n")})
	h.fake.On([]string{"systemctl", "is-enabled", "teamchat-lxc-boot.service"}, execx.Result{Stdout: []byte("disabled\n"), ExitCode: 1})
	return h
}

// kept is a session the restore found already running: nothing for set-going to do.
func kept(name, prefix, dir string) restore.Entry {
	e := pending(name, prefix, dir)
	e.Going = restore.GoingNone
	return e
}

func verifyReport(h *harness, args ...string) (string, term.ExitCode) {
	h.out.Reset()
	h.errOut.Reset()
	code := h.run(append([]string{"verify-restore"}, args...)...)
	return strings.ReplaceAll(strings.TrimSuffix(h.stdout(), "\n"), "\n", "|"), code
}

func TestVerifyRestoreRefusesWhenNoRestoreWasRecordedOrItIsFromAnEarlierBoot(t *testing.T) {
	h := verifyHost(t)
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
	contains(t, "none", h.stderr(), "no session restore has been recorded")

	h = verifyHost(t)
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("earlier-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"))
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("this-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
	contains(t, "earlier", h.stderr(), "ERROR: the last session restore ran in an earlier boot, so it says nothing about this one; nothing restored these sessions since this machine started.")

	h = verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"))
	h.env["CCY_BOOT_ID_FILE"] = filepath.Join(h.root, "no-boot-id")
	h.app.cfg.BootIDFile = ""
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
	contains(t, "no boot id", h.stderr(), "this boot's id could not be read")
}

// Where session restore is not enabled, a restore that never ran is that, and is said as that; the
// verdict stays a failure (issue 265).
func TestVerifyRestoreSaysWhenSessionRestoreIsNotEnabled(t *testing.T) {
	const off = "session restore is off for this user"
	h := verifyHost(t)
	if err := os.RemoveAll(filepath.Join(h.env["HOME"], ".config", "systemd", "user", "default.target.wants")); err != nil {
		t.Fatal(err)
	}
	if _, code := verifyReport(h); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	contains(t, "none, off", h.stderr(), off)

	h = verifyHost(t)
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("earlier-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEntries(t, h, kept("ccy-z", "ccy", "/srv/z"))
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("this-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := verifyReport(h); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	contains(t, "earlier", h.stderr(), "ran in an earlier boot")
	contains(t, "earlier, off", h.stderr(), off)

	h = verifyHost(t)
	wants := filepath.Join(h.env["HOME"], ".config", "systemd", "user", "default.target.wants")
	if err := os.MkdirAll(wants, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wants, "ccy-sessions-restore.service"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := verifyReport(h); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(h.stderr(), off) {
		t.Fatalf("enabled, but said off: %s", h.stderr())
	}
}

func TestVerifyRestoreWithNothingRestoredPassesQuietly(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h)
	report, code := verifyReport(h)
	if code != 0 || report != "" {
		t.Fatalf("%d %q", code, report)
	}
	contains(t, "empty", h.stderr(), "This boot's restore brought up no sessions; nothing to verify.")
}

func TestVerifyRestoreNamesEachSessionByItsState(t *testing.T) {
	h := verifyHost(t)
	a, b := "/srv/a", "/srv/b"
	writeEntries(t, h, kept("ccy-a", "ccy", a), kept("ccy-b", "ccy", b), kept("cc-c", "cc", a), kept("ccy-d", "ccy", b), kept("ccy-e", "ccy", a))
	h.sessions("ccy-a 0 "+a, "ccy-b 0 "+b, "cc-c 0 "+a, "ccy-d 0 "+b)
	h.tmuxOut("list-panes", "ccy-a 100\nccy-b 200\ncc-c 300\nccy-d 400\n")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "ccy-b", "Found previous launch configuration\nUse same configuration? [Y/n] \n\n\n")
	showScreen(h, "cc-c", "Select Claude token [0-2]: \n")
	showScreen(h, "ccy-d", "ccy exited with status 1. Press Enter to close this session.\n")
	report, code := verifyReport(h)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{
		"ccy-a OK", "ccy-b WAITING-AT-PROMPT quick-launch", "ccy-d DEAD launcher-exited", "ccy-e DEAD session-not-running",
	} {
		contains(t, "report", report, want)
	}
	if strings.Count(report, "|") != 4 {
		t.Fatalf("one line per restored session: %q", report)
	}
	contains(t, "why", h.stderr(), "Not every restored session is running and past its prompts; attach with ccy-sessions to answer or look.")
}

// fedora-desktop#283: a restored session whose launcher stopped where nobody could answer is held
// on the trampoline's line with its record kept, and its launcher wrote why to its stop file. It
// is reported NOT-STARTED <reason> from that file, live or not, never DEAD; a held pane with no
// stop file is NOT-STARTED unattended-stop, and a stop file that cannot be read fails the run.
func TestVerifyRestoreReportsAnUnattendedStopAsNotStarted(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-t", "ccy", "/srv/t"), kept("ccy-u", "ccy", "/srv/u"), kept("ccy-v", "ccy", "/srv/v"))
	h.sessions("ccy-t 0 /srv/t", "ccy-u 0 /srv/u")
	h.tmuxOut("list-panes", "ccy-t 100\nccy-u 200\n")
	// Both hold only a failed start, and are still judged by what their pane says.
	h.deadPanes = "ccy-t 1\nccy-u 1\n"
	held := "\nccy " + screen.UnattendedStopText + " " + screen.EndedText + "\n"
	showScreen(h, "ccy-t", held)
	showScreen(h, "ccy-u", held)
	writeStop(t, h, "ccy-t", "token-used-up the token has no usage left\n")
	writeStop(t, h, "ccy-v", "token-select nobody could choose a token\n")
	report, code := verifyReport(h)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"ccy-t NOT-STARTED token-used-up", "ccy-u NOT-STARTED unattended-stop", "ccy-v NOT-STARTED token-select"} {
		contains(t, "report", report, want)
	}
	if strings.Contains(report, "DEAD") {
		t.Fatalf("reported dead: %q", report)
	}
	contains(t, "why", h.stderr(), "ccy-t did not start: the token has no usage left\n", "ccy-v did not start: nobody could choose a token\n")

	writeStop(t, h, "ccy-t", "Not A Reason\n")
	h.out.Reset()
	h.errOut.Reset()
	if _, code = verifyReport(h); code != 1 {
		t.Fatalf("a malformed stop file: exit %d", code)
	}
	contains(t, "malformed", h.stderr(), "is not one line of a reason word and a sentence")
}

// writeStop writes the stop file a launcher writes for the session.
func writeStop(t *testing.T, h *harness, name, body string) {
	t.Helper()
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	file := registry.StopFile(regdir, name)
	if err = os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fedora-desktop#108: a boot whose restore started nothing, every record having failed, is not
// "nothing to verify". Each session it could not start is NOT-STARTED with why, the exit is 1, and
// fedora-desktop-self-update verify reads that as a failed restore.
func TestVerifyRestoreReportsEachSessionTheRestoreCouldNotStart(t *testing.T) {
	h := verifyHost(t)
	never := func(name, why string) restore.Entry {
		return restore.Entry{Name: name, Prefix: "ccy", Dir: "/srv/a", Going: restore.GoingNotStarted, Detail: why}
	}
	writeEntries(t, h, never("ccy-a", "no-conversation"), never("ccy-b", "directory-gone"))
	h.sessions()
	report, code := verifyReport(h, "--wait", "5")
	if code != 1 || report != "ccy-a NOT-STARTED no-conversation|ccy-b NOT-STARTED directory-gone" {
		t.Fatalf("%d %q", code, report)
	}
	lacks(t, "not nothing", h.stderr(), "nothing to verify")
	contains(t, "why", h.stderr(), "A session NOT-STARTED was never started by this boot's restore; journalctl --user -u ccy-sessions-restore -b --no-pager | cat says why, and its record is kept.")
}

// fedora-desktop#86: a session restored with --resume is at Claude Code's conversation
// picker, its container up and claude running. It is not restored, and the non-zero exit is
// what fedora-desktop-self-update verify reads as a failed restore.
func TestVerifyRestoreReportsASessionAtTheConversationPicker(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "screen", "testdata", "picker-wide.txt"))
	if err != nil {
		t.Fatal(err)
	}
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), kept("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", string(raw))
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h)
	if code != 1 || report != "ccy-a WAITING-AT-PROMPT thread-picker|cc-c OK" {
		t.Fatalf("%d %q", code, report)
	}
	contains(t, "why", h.stderr(), "Not every restored session is running and past its prompts")
}

func TestVerifyRestorePassesWhenEverythingIsPastItsPrompts(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), kept("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h)
	if code != 0 || report != "ccy-a OK|cc-c OK" {
		t.Fatalf("%d %q", code, report)
	}
	if h.stderr() != "teamchat-lxc-boot.service is disabled, so there is no LXC set to verify.\n" {
		t.Fatalf("stderr %q", h.stderr())
	}
}

func TestACcySessionWhoseContainerIsNotUpIsStartingAndWaitGivesUpAtTheDeadline(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-b", "ccy", "/srv/b"))
	h.sessions("ccy-b 0 /srv/b")
	showScreen(h, "ccy-b", "Building image...\n")
	report, code := verifyReport(h, "--wait", "0")
	if code != term.ExitBusy || report != "ccy-b STARTING" {
		t.Fatalf("%d %q", code, report)
	}
}

// A restore that leaves a session SETTING-GOING, or a container not yet up, is not a failure
// the infra check can treat as one: it is still waiting, and says so with its own exit code
// (lts-agentic-ccy#194). Any session that has failed outranks one that is waiting.
func TestVerifyRestoreExitsWaitingNotFailedForSessionsLeftSettingGoingOrStarting(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), pending("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h, "--wait", "0")
	if code != term.ExitBusy || report != "ccy-a OK|cc-c SETTING-GOING" {
		t.Fatalf("a session left SETTING-GOING: want exit %d, got %d %q", term.ExitBusy, code, report)
	}
	contains(t, "waiting", h.stderr(), "still waiting")
	contains(t, "not a failure", h.stderr(), "No restored session has failed, but not all have settled yet")
	lacks(t, "not the failure line", h.stderr(), "Not every restored session is running")

	h = verifyHost(t)
	writeEntries(t, h, kept("ccy-b", "ccy", "/srv/b"))
	h.sessions("ccy-b 0 /srv/b")
	showScreen(h, "ccy-b", "Building image...\n")
	if report, code = verifyReport(h, "--wait", "0"); code != term.ExitBusy || report != "ccy-b STARTING" {
		t.Fatalf("a session still STARTING: want exit %d, got %d %q", term.ExitBusy, code, report)
	}

	h = verifyHost(t)
	e := kept("ccy-a", "ccy", "/srv/a")
	e.Going, e.Detail = restore.GoingUntouched, "busy-before-set-going"
	writeEntries(t, h, e, pending("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "cc-c", screentest.Ready)
	if report, code = verifyReport(h, "--wait", "0"); code != term.ExitFailure || report != "ccy-a NOT-SET-GOING busy-before-set-going|cc-c SETTING-GOING" {
		t.Fatalf("a failed session beside a waiting one: want exit %d, got %d %q", term.ExitFailure, code, report)
	}
}

// Every failed word outranks a session still waiting, not only the one the case above uses.
func TestVerifyRestoreEveryFailedWordBesideAWaitingSessionIsExit1(t *testing.T) {
	never := restore.Entry{Name: "ccy-a", Prefix: "ccy", Dir: "/srv/a", Going: restore.GoingNotStarted, Detail: "no-conversation"}
	for _, c := range []struct {
		word  string
		setup func(t *testing.T, h *harness)
	}{
		{"ccy-a DEAD session-not-running", func(t *testing.T, h *harness) {
			t.Helper()
			writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), pending("cc-c", "cc", "/srv/a"))
			h.sessions("cc-c 0 /srv/a")
		}},
		{"ccy-a WAITING-AT-PROMPT quick-launch", func(t *testing.T, h *harness) {
			t.Helper()
			writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), pending("cc-c", "cc", "/srv/a"))
			h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
			showScreen(h, "ccy-a", "Found previous launch configuration\nUse same configuration? [Y/n] \n\n\n")
		}},
		{"ccy-a NOT-STARTED no-conversation", func(t *testing.T, h *harness) {
			t.Helper()
			writeEntries(t, h, never, pending("cc-c", "cc", "/srv/a"))
			h.sessions("cc-c 0 /srv/a")
		}},
	} {
		t.Run(c.word, func(t *testing.T) {
			h := verifyHost(t)
			c.setup(t, h)
			showScreen(h, "cc-c", screentest.Ready)
			report, code := verifyReport(h)
			if code != term.ExitFailure || report != c.word+"|cc-c SETTING-GOING" {
				t.Fatalf("want exit %d and %q beside a waiting session, got %d %q", term.ExitFailure, c.word, code, report)
			}
		})
	}
}

// A container that is down is a failure whatever the sessions say: a waiting session beside it
// must not make the run read as waiting.
func TestVerifyRestoreADownContainerOutranksASessionStillWaiting(t *testing.T) {
	h := lxcHost(t)
	setStatus(t, h, "this-boot", down("c1", "STOPPED"))
	writeEntries(t, h, pending("cc-c", "cc", "/srv/c"))
	h.sessions("cc-c 0 /srv/c")
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h)
	if code != term.ExitFailure || report != "cc-c SETTING-GOING|lxc:c1 NOT-RUNNING STOPPED" {
		t.Fatalf("want exit %d, got %d %q", term.ExitFailure, code, report)
	}
}

func TestVerifyRestoreHelpSaysWhatEachExitCodeMeans(t *testing.T) {
	h := verifyHost(t)
	exitCodeIs(t, h.run("verify-restore", "--help"), 0, h)
	contains(t, "all going", h.stdout(), "only if all are OK")
	contains(t, "waiting", h.stdout(), "exit 75 if none has")
	contains(t, "failed", h.stdout(), "if any has failed")
}

func TestVerifyRestoreWaitPollsUntilTheRestoreHasSettled(t *testing.T) {
	// A settled failure ends the wait at once: the same answer twice, nothing transient.
	h := verifyHost(t)
	e := kept("ccy-a", "ccy", "/srv/a")
	e.Going, e.Detail = restore.GoingUntouched, "no-transcript"
	writeEntries(t, h, e)
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	report, code := verifyReport(h, "--wait", "60")
	if code != 1 || report != "ccy-a NOT-SET-GOING no-transcript" || len(h.pauses) != 1 {
		t.Fatalf("%d %q %v", code, report, h.pauses)
	}

	// A pending one keeps it waiting to the end.
	h = verifyHost(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "1"
	writeEntries(t, h, pending("ccy-a", "ccy", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	report, code = verifyReport(h, "--wait", "3")
	if code != term.ExitBusy || report != "ccy-a SETTING-GOING" || len(h.pauses) != 3 || h.pauses[0] != time.Second {
		t.Fatalf("%d %q %v", code, report, h.pauses)
	}
}

// The restore writes its manifest once, at its end, so a check run while it is still starting
// sessions finds none, or an earlier boot's, and has to wait for this boot's (issue 276).
func TestVerifyRestoreWaitWaitsForThisBootsManifest(t *testing.T) {
	for name, earlier := range map[string]bool{"no manifest yet": false, "an earlier boot's": true} {
		t.Run(name, func(t *testing.T) {
			h := verifyHost(t)
			h.env["CCY_SESSIONS_POLL_SECONDS"] = "1"
			if earlier {
				if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("earlier-boot\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				writeEntries(t, h, kept("ccy-z", "ccy", "/srv/z"))
				if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("this-boot\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			h.sessions("ccy-a 0 /srv/a")
			showScreen(h, "ccy-a", screentest.Ready)
			h.app.Pause = func(d time.Duration, _ <-chan os.Signal) bool {
				h.pauses = append(h.pauses, d)
				h.clock = h.clock.Add(d)
				writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"))
				return false
			}
			report, code := verifyReport(h, "--wait", "30")
			if code != 0 || report != "ccy-a OK" {
				t.Fatalf("%d %q %s", code, report, h.stderr())
			}
		})
	}
}

func TestVerifyRestoreWaitThatEndsWithNoManifestStillFails(t *testing.T) {
	h := verifyHost(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "1"
	_, code := verifyReport(h, "--wait", "3")
	if code != term.ExitFailure || len(h.pauses) != 3 {
		t.Fatalf("%d %v", code, h.pauses)
	}
	contains(t, "none", h.stderr(), "no session restore has been recorded")
}

func TestVerifyRestoreWaitThatEndsOnAnEarlierBootsManifestStillFails(t *testing.T) {
	h := verifyHost(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "1"
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("earlier-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEntries(t, h, kept("ccy-z", "ccy", "/srv/z"))
	if err := os.WriteFile(h.env["CCY_BOOT_ID_FILE"], []byte("this-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, code := verifyReport(h, "--wait", "3")
	if code != term.ExitFailure || len(h.pauses) != 3 {
		t.Fatalf("%d %v", code, h.pauses)
	}
	contains(t, "earlier", h.stderr(), "ran in an earlier boot")
}

func TestVerifyRestoreWaitSeesWhatSetGoingWritesMeanwhile(t *testing.T) {
	h := verifyHost(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "1"
	writeEntries(t, h, pending("ccy-a", "ccy", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	h.app.Pause = func(d time.Duration, _ <-chan os.Signal) bool {
		h.pauses = append(h.pauses, d)
		h.clock = h.clock.Add(d)
		writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"))
		return false
	}
	report, code := verifyReport(h, "--wait", "30")
	if code != 0 || report != "ccy-a OK" {
		t.Fatalf("%d %q", code, report)
	}
}

func TestVerifyRestoreChecksThatWhatWasTypedWasTaken(t *testing.T) {
	h := verifyHost(t)
	a := realDir(t, h, "a")
	conv := ccyTranscript(a)
	writeTranscript(t, conv, 5000)
	at := h.clock.Unix()
	e := kept("ccy-a", "ccy", a)
	e.Going, e.At, e.Detail, e.Transcript = restore.GoingCompact, time.Unix(at, 0), "5000", conv
	writeEntries(t, h, e)
	h.sessions("ccy-a 0 " + a)
	showScreen(h, "ccy-a", screentest.Ready)

	h.env["CCY_SESSIONS_START_WINDOW"] = "3600"
	if report, code := verifyReport(h); code != term.ExitBusy || report != "ccy-a SETTING-GOING" {
		t.Fatalf("typed, not yet taken, inside the window: %d %q", code, report)
	}
	h.env["CCY_SESSIONS_START_WINDOW"] = "0"
	if report, code := verifyReport(h); code != 1 || report != "ccy-a NOT-SET-GOING compact-not-started" {
		t.Fatalf("not taken by the end of the window: %d %q", code, report)
	}
	tookInput(h, conv)
	if report, code := verifyReport(h); code != 0 || report != "ccy-a OK" {
		t.Fatalf("taken: %d %q", code, report)
	}
}

func TestVerifyRestoreReportsWhatSetGoingLeftAlone(t *testing.T) {
	h := verifyHost(t)
	e1 := kept("ccy-a", "ccy", "/srv/a")
	e1.Going, e1.Detail = restore.GoingUntouched, "busy-before-set-going"
	writeEntries(t, h, e1, pending("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h)
	if code != 1 || report != "ccy-a NOT-SET-GOING busy-before-set-going|cc-c SETTING-GOING" {
		t.Fatalf("%d %q", code, report)
	}
}

func TestVerifyRestoreSaysWhetherASetGoingIsComingForASessionStillWaiting(t *testing.T) {
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"), pending("cc-c", "cc", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a", "cc-c 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	showScreen(h, "cc-c", screentest.Ready)
	report, code := verifyReport(h)
	if code != term.ExitBusy || report != "ccy-a OK|cc-c SETTING-GOING" {
		t.Fatalf("%d %q", code, report)
	}
	notRun := "cc-c is still waiting to be set going, and no ccy-sessions set-going is running to do it: once journalctl --user -u ccy-sessions-set-going -b --no-pager | cat shows this boot's has ended or never started, run ccy-sessions set-going."
	if !strings.Contains(h.stderr(), notRun) {
		t.Fatalf("no set-going running: stderr %q", h.stderr())
	}

	release, err := manifestStore(t, h).LockSetGoing(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if releaseErr := release(); releaseErr != nil {
			t.Error(releaseErr)
		}
	})
	report, code = verifyReport(h)
	if code != term.ExitBusy || report != "ccy-a OK|cc-c SETTING-GOING" {
		t.Fatalf("%d %q", code, report)
	}
	running := "cc-c is still waiting to be set going; a ccy-sessions set-going is running and is to do it"
	if !strings.Contains(h.stderr(), running) || strings.Contains(h.stderr(), notRun) {
		t.Fatalf("a set-going running: stderr %q", h.stderr())
	}
}

func TestVerifyRestoreSaysNothingOfSetGoingForASessionTypedInto(t *testing.T) {
	h := verifyHost(t)
	e := kept("ccy-a", "ccy", "/srv/a")
	e.Going, e.Detail = restore.GoingUntouched, "busy-before-set-going"
	writeEntries(t, h, e)
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	if _, code := verifyReport(h); code != 1 || strings.Contains(h.stderr(), "waiting to be set going") {
		t.Fatalf("%d stderr %q", code, h.stderr())
	}
}

func TestVerifyRestoreIsAFailureWhenAProbeFails(t *testing.T) {
	// A screen that cannot be read fails the whole report: "could not look" is not "dead".
	h := verifyHost(t)
	writeEntries(t, h, kept("ccy-b", "ccy", "/srv/b"))
	h.sessions("ccy-b 0 /srv/b")
	h.tmuxFail("capture-pane", "can't find pane")
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
	contains(t, "screen", h.stderr(), "screen of ccy-b could not be read")

	h = verifyHost(t)
	writeEntries(t, h, kept("ccy-b", "ccy", "/srv/b"))
	h.tmuxFail("list-sessions", "lost server")
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}

	h = verifyHost(t)
	writeEntries(t, h, kept("ccy-b", "ccy", "/srv/b"))
	h.sessions("ccy-b 0 /srv/b")
	h.fake.On([]string{"ps"}, execx.Result{ExitCode: 1, Stderr: []byte("ps gone")})
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}

	h = verifyHost(t)
	writeEntries(t, h, kept("ccy-a", "ccy", "/srv/a"))
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	h.fake.On([]string{"podman", "ps"}, execx.Result{ExitCode: 1, Stderr: []byte("podman: cannot connect")})
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
	contains(t, "engine", h.stderr(), "ERROR: podman ps failed: podman: cannot connect")

	h = verifyHost(t)
	e := kept("ccy-a", "ccy", "/srv/a")
	e.Going, e.At, e.Transcript = restore.GoingContinue, time.Unix(1, 0), filepath.Join(h.root, "no-such-transcript")
	writeEntries(t, h, e)
	h.sessions("ccy-a 0 /srv/a")
	showScreen(h, "ccy-a", screentest.Ready)
	if _, code := verifyReport(h); code != 1 {
		t.Fatalf("exit %d", code)
	}
}

func TestVerifyRestoreUsageMistakes(t *testing.T) {
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"--wait", "soon"}, "--wait needs a whole number of seconds; got 'soon'."},
		{[]string{"--wait"}, "--wait needs a whole number of seconds; got ''."},
		{[]string{"--wait", "-1"}, "--wait needs a whole number of seconds; got '-1'."},
		{[]string{"--wait", "86401"}, "--wait takes at most 86400 seconds; got '86401'."},
		{[]string{"--wait", "9223372037"}, "--wait takes at most 86400 seconds; got '9223372037'."},
		{[]string{"--bogus"}, "unknown verify-restore option '--bogus'."},
	}
	for _, c := range cases {
		h := verifyHost(t)
		exitCodeIs(t, h.run(append([]string{"verify-restore"}, c.args...)...), 64, h)
		if want := "ccy-sessions: " + c.msg + " See ccy-sessions --help.\n"; h.stderr() != want {
			t.Fatalf("%v: %q", c.args, h.stderr())
		}
	}
}
