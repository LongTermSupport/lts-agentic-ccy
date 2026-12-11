package tokenfailover

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// alerted is whether the session's episode already sent its message.
func (w waiting) alerted(session string) bool {
	_, err := os.Stat(filepath.Join(w.r.base, "token-failover", "alerted", session))

	return err == nil
}

// An empty range tells the team's coordinator once, naming the session, the tokens by name and the
// earliest reset: it is a person's decision whether to wait, and the message is how they learn.
func TestAnEmptyRangeTellsTheCoordinatorOnceWithNamesAndTheReset(t *testing.T) {
	w := newWaiting(t)

	w.r.run()

	if len(w.r.alerts) != 1 {
		t.Fatalf("one message per episode, got %d: %q", len(w.r.alerts), w.r.alerts)
	}

	text := w.r.alerts[0]
	for _, want := range []string{"ccy-a", "alpha", "beta", "gamma", time.Unix(w.early, 0).UTC().Format(time.RFC3339)} {
		if !strings.Contains(text, want) {
			t.Fatalf("the message must name %q: %q", want, text)
		}
	}
}

// The same episode, run after run, sends nothing more: the owner reads one message, not one a
// minute.
func TestTheSameEpisodeSendsNoSecondMessage(t *testing.T) {
	w := newWaiting(t)

	w.r.run()
	w.r.clock += 600
	w.r.run()
	w.r.clock += 600
	w.r.run()

	if len(w.r.alerts) != 1 {
		t.Fatalf("a repeated run of one episode must not repeat the message: %q", w.r.alerts)
	}
}

// A move ends the episode, so a later empty range is news again.
func TestAMoveStartsANewEpisode(t *testing.T) {
	w := newWaiting(t)

	w.r.run()

	w.r.clock = w.early + 60
	w.r.setUsage(map[string]float64{"gamma": 10})
	w.r.onRestore = func() { w.r.restoreOnto("gamma") }
	w.r.run()

	if w.alerted("ccy-a") {
		t.Fatal("the move must end the episode's mark")
	}
}

// After the move the session is limited again on its new token, every other token noted out of
// usage: that is a new episode, and the coordinator is told again.
func TestALaterEmptyRangeAfterAMoveTellsAgain(t *testing.T) {
	w := newWaiting(t)

	w.r.run()

	w.r.clock = w.early + 60
	w.r.setUsage(map[string]float64{"gamma": 10})
	w.r.onRestore = func() { w.r.restoreOnto("gamma") }
	w.r.run()

	again := w.r.clock + 3600
	for _, token := range []string{"alpha", "beta"} {
		w.r.put(filepath.Join(w.r.base, "token-failover", "exhausted", token), strconv.FormatInt(again, 10)+"\n")
	}

	w.r.onRestore = nil
	w.r.snapshot(dirA, 100)
	w.r.setUsage(map[string]float64{"alpha": 100, "beta": 100, "gamma": 100})
	w.r.run()

	if len(w.r.alerts) != 2 {
		t.Fatalf("a new episode after a move must tell again: %q", w.r.alerts)
	}
}

// A message that did not go is not marked as sent: the next run tries again, and the run says so.
func TestAFailedMessageIsRetriedNotMarkedSent(t *testing.T) {
	w := newWaiting(t)
	w.r.alertFails = true

	res := w.r.run()

	if res.code == 0 || !strings.Contains(res.line("ccy-a"), "homeserver unreachable") {
		t.Fatalf("a failed alert must fail loudly with the reason: %+v %q", res.code, res.line("ccy-a"))
	}

	if w.alerted("ccy-a") {
		t.Fatal("a message that did not go must not be marked sent")
	}

	w.r.alertFails = false
	w.r.run()

	if len(w.r.alerts) != 1 {
		t.Fatalf("the retry must send the message: %q", w.r.alerts)
	}
}

// The message carries names, never a value: the token files are not read for it, and the engine
// holds nothing it could leak, but the test pins it for the day that changes.
func TestTheMessageHoldsNoTokenValue(t *testing.T) {
	w := newWaiting(t)
	secret := "sk-ant-oat01-" + strings.Repeat("x", 40)

	for _, name := range []string{"alpha", "beta", "gamma"} {
		w.r.put(filepath.Join(w.r.home, ".config", "ccy", "tokens", name), secret+"\n")
	}

	w.r.run()

	if len(w.r.alerts) != 1 || strings.Contains(w.r.alerts[0], secret) || strings.Contains(w.r.alerts[0], "sk-ant") {
		t.Fatalf("no token value may reach the message: %q", w.r.alerts)
	}
}

// A good send leaves its mark, and a wait that ran out with the range still empty is the same
// episode: the owner is not told again just because the wait ended.
func TestAnExpiredWaitWithTheRangeStillEmptyDoesNotTellAgain(t *testing.T) {
	w := newWaiting(t)

	w.r.run()

	if !w.alerted("ccy-a") {
		t.Fatal("a good send must leave its mark")
	}

	later := w.r.clock + 7200
	for _, token := range []string{"beta", "gamma"} {
		w.r.put(filepath.Join(w.r.base, "token-failover", "exhausted", token), strconv.FormatInt(later, 10)+"\n")
	}

	w.r.clock = w.early + 60
	res := w.r.run()

	if res.code != 1 || len(w.r.alerts) != 1 {
		t.Fatalf("the same episode must not send again after its wait ran out: code %d, %q", res.code, w.r.alerts)
	}
}

// A dry run says what it would do and does none of it: no message and no mark.
func TestADryRunSendsNothingAndMarksNothing(t *testing.T) {
	w := newWaiting(t)

	w.r.run("-n")

	if len(w.r.alerts) != 0 || w.alerted("ccy-a") || w.recorded(t, "ccy-a") != "" {
		t.Fatalf("a dry run must send and write nothing: %q alerted=%v waiting=%q", w.r.alerts, w.alerted("ccy-a"), w.recorded(t, "ccy-a"))
	}
}

// With no other token noted out of usage, the session's own reported reset is the one to wait for.
func TestTheSessionsOwnResetIsTheWaitWhenNoTokenIsNoted(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.setUsage(map[string]float64{"beta": 100})

	res := r.run()

	want := time.Unix(now+3*3600, 0).UTC().Format(time.RFC3339)
	if res.code != 1 || !strings.Contains(res.line("ccy-a"), want) {
		t.Fatalf("the line must name the session's own reset %s: %d %q", want, res.code, res.line("ccy-a"))
	}
}

// The wait is over at the reset second itself and not before it.
func TestTheWaitEndsAtTheResetSecond(t *testing.T) {
	w := newWaiting(t)
	mark := filepath.Join(w.r.base, "token-failover", "waiting", "ccy-a")

	w.r.put(mark, strconv.FormatInt(w.r.clock+1, 10)+"\n")

	if line := w.r.run().line("ccy-a"); !strings.HasPrefix(line, "ccy-a WAITING ") {
		t.Fatalf("one second before the reset the session still waits: %q", line)
	}

	w.r.put(mark, strconv.FormatInt(w.r.clock, 10)+"\n")

	if line := w.r.run().line("ccy-a"); strings.HasPrefix(line, "ccy-a WAITING ") {
		t.Fatalf("at the reset second the wait is over: %q", line)
	}
}
