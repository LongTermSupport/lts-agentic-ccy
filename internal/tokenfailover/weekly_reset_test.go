package tokenfailover

import (
	"strings"
	"testing"
)

const (
	resetSoon  = "2026-12-10T00:00:00Z"
	resetLater = "2026-12-12T00:00:00Z"
	resetLast  = "2026-12-14T00:00:00Z"
	// resetPast is before the rig's clock: a cached reading of a window that has since rolled over.
	resetPast = "2026-12-01T00:00:00Z"
)

const (
	// plainList is a list with no tier: its order is the priority, as it always was.
	plainList = "ccy-a alpha beta gamma"
	// oneTier is a list whose last two tokens are one tier, joined with a comma.
	oneTier = "ccy-a alpha beta,gamma"
)

// Issue 196: the order of a list is its priority between groups, and a seat is moved to the first
// token in it with headroom. Only inside a tier, a group of tokens joined with a comma, does the
// token whose weekly allowance resets soonest win, because that allowance is spent first.
func TestAMoveGoesToTheFirstTokenWithHeadroomAndWithinATierToTheSoonestReset(t *testing.T) {
	for _, tc := range []struct {
		name   string
		lists  string
		resets map[string]string
		usage  map[string]float64
		want   string
	}{
		{"a plain list keeps its order whatever the resets", plainList, map[string]string{"beta": resetLater, "gamma": resetSoon}, nil, "beta"},
		{"a plain list moves on when the first is over the ceiling", plainList, map[string]string{"beta": resetLater, "gamma": resetSoon}, map[string]float64{"beta": 95}, "gamma"},
		{"within a tier the later listed token resets sooner", oneTier, map[string]string{"beta": resetLater, "gamma": resetSoon}, nil, "gamma"},
		{"within a tier the first listed token resets sooner", oneTier, map[string]string{"beta": resetSoon, "gamma": resetLater}, nil, "beta"},
		{"within a tier equal resets keep the list order", oneTier, map[string]string{"beta": resetLater, "gamma": resetLater}, nil, "beta"},
		{"within a tier a reset that is not reported does not beat one that is", oneTier, map[string]string{"gamma": resetLast}, nil, "gamma"},
		{"within a tier no reset reported keeps the list order", oneTier, nil, nil, "beta"},
		{"within a tier a reset already past is no reset", oneTier, map[string]string{"beta": resetLater, "gamma": resetPast}, nil, "beta"},
		{"within a tier a reset already past on the first does not beat a future one", oneTier, map[string]string{"beta": resetPast, "gamma": resetLater}, nil, "gamma"},
		{"within a tier a sooner token over the ceiling is not chosen", oneTier, map[string]string{"beta": resetLater, "gamma": resetSoon}, map[string]float64{"gamma": 95}, "beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.seat("ccy-a", dirA, "alpha", "beta", "gamma")
			r.lists = tc.lists + "\n"
			r.snapshot(dirA, 100)
			r.weeklyReset = tc.resets
			r.setUsage(tc.usage)
			r.onRestore = func() { r.restoreOnto(r.tokenOf("ccy-a")) }

			res := r.run()
			if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
				t.Fatalf("got %+v", res)
			}

			if got := r.tokenOf("ccy-a"); got != tc.want {
				t.Fatalf("moved to %s, want %s (%+v)", got, tc.want, res)
			}
		})
	}
}

// A tier is a comma-joined group of tokens in a session's list. A list without a comma parses as it
// always did, each token its own tier; the tokens a session may use are all of them either way.
func TestTheTokenListsReadTiersAndKeepTheTokensFlat(t *testing.T) {
	got, err := parseLists([]byte("ccy-a alpha beta,gamma delta\nccy-b alpha beta\n"))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}

	if want := []string{"alpha", "beta", "gamma", "delta"}; strings.Join(got[0].tokens, " ") != strings.Join(want, " ") {
		t.Fatalf("tokens %v, want %v", got[0].tokens, want)
	}

	if len(got[0].tiers) != 3 || strings.Join(got[0].tiers[1], ",") != "beta,gamma" {
		t.Fatalf("tiers %v", got[0].tiers)
	}

	if len(got[1].tiers) != 2 || len(got[1].tiers[0]) != 1 {
		t.Fatalf("a list with no comma is a tier per token: %v", got[1].tiers)
	}
}

// A comma that does not join two token names is not a tier: the list is refused, not guessed at.
func TestATierWithAnEmptyOrUnusableMemberIsRefused(t *testing.T) {
	for _, line := range []string{"ccy-a alpha,", "ccy-a ,alpha", "ccy-a alpha,,beta", "ccy-a alpha,bad/name"} {
		if _, err := parseLists([]byte(line + "\n")); err == nil {
			t.Fatalf("%q was accepted", line)
		}
	}
}
