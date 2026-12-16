package tokenfailover

import (
	"strings"
	"testing"
	"time"
)

const refusedUntil = "2030-01-15T12:02:00Z"

func refusedReport(retryAt string) []byte {
	member := ""
	if retryAt != "" {
		member = `,"retry_at":"` + retryAt + `"`
	}

	return []byte(`{"schema":1,"generated_at":"2030-01-15T12:00:00Z","error":null,"tokens":[` +
		`{"name":"work","status":"unavailable","reason":"rate limited","five_hour_pct":null,"seven_day_pct":null,` +
		`"resets":{"five_hour":null,"seven_day":null},"http_status":429,"warnings":[],"shadowed":[]` + member + `}]}`)
}

func epoch(t *testing.T, text string) int64 {
	t.Helper()

	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}

	return at.Unix()
}

func refusedVerdict(t *testing.T, retryAt, now string) TokenVerdict {
	t.Helper()

	v, ok := ParseReport(refusedReport(retryAt), 90, epoch(t, now)).Token("work")
	if !ok {
		t.Fatal("the report lacks the token")
	}

	return v
}

// A token refused until later is not one to move a session onto, and its table row says when.
func TestARefusedTokenIsUnreadWithTheTimeItMayBeTried(t *testing.T) {
	v := refusedVerdict(t, refusedUntil, "2030-01-15T12:00:30Z")

	if v.Verdict != VerdictUnread || !strings.Contains(v.Detail, "REFUSED") || !strings.Contains(v.Detail, refusedUntil) {
		t.Fatalf("verdict %+v", v)
	}
}

// A retry time already past holds nothing back: the token reads as any unavailable one.
func TestARefusalWhoseTimeHasPassedIsAnOrdinaryUnavailableToken(t *testing.T) {
	v := refusedVerdict(t, refusedUntil, "2030-01-15T12:05:00Z")

	if v.Verdict != VerdictUnread || strings.Contains(v.Detail, "REFUSED") || !strings.Contains(v.Detail, "rate limited") {
		t.Fatalf("verdict %+v", v)
	}
}

// A refusal that carried figures reads as ok to the report, and the provider still said wait.
func TestARefusalThatCarriedFiguresIsStillHeldBack(t *testing.T) {
	doc := []byte(`{"schema":1,"generated_at":"2030-01-15T12:00:00Z","error":null,"tokens":[` +
		`{"name":"work","status":"ok","reason":null,"five_hour_pct":10,"seven_day_pct":20,` +
		`"resets":{"five_hour":"2030-01-15T17:00:00Z","seven_day":"2030-01-20T00:00:00Z"},"binding_limit":"five_hour",` +
		`"http_status":429,"warnings":[],"shadowed":[],"retry_at":"` + refusedUntil + `"}]}`)

	v, ok := ParseReport(doc, 90, epoch(t, "2030-01-15T12:00:30Z")).Token("work")

	if !ok || v.Verdict != VerdictUnread || !strings.Contains(v.Detail, "REFUSED") {
		t.Fatalf("verdict %+v", v)
	}
}

func TestAnUnavailableTokenWithNoRetryTimeIsReadAsBefore(t *testing.T) {
	v := refusedVerdict(t, "", "2030-01-15T12:00:30Z")

	if v.Verdict != VerdictUnread || v.Detail != "usage unavailable, rate limited" {
		t.Fatalf("verdict %+v", v)
	}
}
