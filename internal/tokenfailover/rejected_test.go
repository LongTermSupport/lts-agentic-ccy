package tokenfailover

import (
	"strings"
	"testing"
)

// Issue 164: a token the provider rejects outright (HTTP 401) is a verdict of its own, because
// waiting never fixes it and a session on it is stuck. Any other unavailable token stays unread.
func TestReportARejectedTokenIsJudgedRejected(t *testing.T) {
	doc := `{"schema": 1, "tokens": [
	 {"name": "rej", "status": "unavailable", "reason": "HTTP 401", "http_status": 401, "five_hour_pct": null, "seven_day_pct": null},
	 {"name": "forbidden", "status": "unavailable", "reason": "HTTP 403", "http_status": 403, "five_hour_pct": null, "seven_day_pct": null},
	 {"name": "down", "status": "unavailable", "reason": "no answer", "http_status": null, "five_hour_pct": null, "seven_day_pct": null},
	 {"name": "fine", "status": "ok", "http_status": 200, "five_hour_pct": 10, "seven_day_pct": 20}]}`

	report := ParseReport([]byte(doc), 70, now)

	rej, found := report.Token("rej")
	if !found || rej.Verdict != VerdictRejected {
		t.Fatalf("a 401 token: %+v %v, want the verdict %q", rej, found, VerdictRejected)
	}

	if !strings.Contains(rej.Detail, "401") || !strings.Contains(rej.Detail, "replace") {
		t.Errorf("the detail should name the 401 and say to replace the token: %q", rej.Detail)
	}

	for _, name := range []string{"forbidden", "down"} {
		verdict, found := report.Token(name)
		if !found || verdict.Verdict != VerdictUnread {
			t.Errorf("%s: %+v %v, want unread: only a 401 is a rejection", name, verdict, found)
		}
	}

	fine, found := report.Token("fine")
	if !found || fine.Verdict != VerdictOK {
		t.Errorf("fine: %+v %v, want ok", fine, found)
	}
}

const rejectedAlpha = `{"name": "alpha", "status": "unavailable", "reason": "HTTP 401", "http_status": 401, "five_hour_pct": null, "seven_day_pct": null}`

// A session on a token the provider rejects is moved to the next token with headroom, like one at
// its limit: nothing but a replaced token fixes it, and no limit screen will ever say so.
func TestASessionOnARejectedTokenIsMoved(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 10)
	r.usage = `{"schema": 1, "tokens": [` + rejectedAlpha + `,
	 {"name": "beta", "status": "ok", "five_hour_pct": 10, "seven_day_pct": 5}]}`
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("a session on a rejected token: %+v", res)
	}

	if got := r.tokenOf("ccy-a"); got != "beta" {
		t.Fatalf("the record is on %s, want beta", got)
	}

	// Nothing is waited for: a token replaced under the same name is usable at once, so the
	// rejected one is not noted out of usage for the hours a used-up one is.
	if got := holdOf(t, r.stateDir(), now); got.held {
		t.Fatalf("the rejected token was noted out of usage until %d", got.until)
	}
}

// A session that is not running has its record on a rejected token treated like one on a used-up
// token: the record is pointed at a token that works, so the restore never starts it on a dead one.
func TestARecordOnARejectedTokenIsRetargeted(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-b", dirB, "alpha", "beta")
	delete(r.tmux, "ccy-b")
	r.usage = `{"schema": 1, "tokens": [` + rejectedAlpha + `,
	 {"name": "beta", "status": "ok", "five_hour_pct": 10, "seven_day_pct": 5}]}`

	if res := r.run("--dry-run"); !strings.HasPrefix(res.line("ccy-b"), "ccy-b WOULD-RETARGET ") || r.tokenOf("ccy-b") != "alpha" {
		t.Fatalf("dry run: %+v", res)
	}

	if res := r.run(); !strings.HasPrefix(res.line("ccy-b"), "ccy-b RETARGETED ") || r.tokenOf("ccy-b") != "beta" {
		t.Fatalf("not running: %+v", res)
	}
}

// A rejected token is never where a session is moved to, not even as the last resort an unread
// token can be: the session would land on a token that fails the same way.
func TestARejectedTokenIsNeverTheLastResort(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.usage = `{"schema": 1, "tokens": [
	 {"name": "alpha", "status": "ok", "five_hour_pct": 100, "seven_day_pct": 5, "resets": {"five_hour": "` + ahead + `"}},
	 {"name": "beta", "status": "unavailable", "reason": "HTTP 401", "http_status": 401, "five_hour_pct": null, "seven_day_pct": null}]}`
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if res.code != 1 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a NO-HEADROOM ") || len(r.killed) != 0 {
		t.Fatalf("a rejected token as the only other token: %+v killed %v", res, r.killed)
	}
}
