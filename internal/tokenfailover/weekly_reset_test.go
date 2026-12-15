package tokenfailover

import (
	"strings"
	"testing"
)

const (
	resetSoon  = "2026-12-10T00:00:00Z"
	resetLater = "2026-12-12T00:00:00Z"
	resetLast  = "2026-12-14T00:00:00Z"
)

// Issue 196: a seat is moved to the token whose weekly allowance resets soonest, among those with
// headroom, because the allowance that resets soonest is spent first and the later ones are kept.
// The list order only breaks a tie.
func TestAMoveGoesToTheTokenWhoseWeeklyAllowanceResetsSoonest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		resets map[string]string
		usage  map[string]float64
		want   string
	}{
		{"the later listed token resets sooner", map[string]string{"beta": resetLater, "gamma": resetSoon}, nil, "gamma"},
		{"the first listed token resets sooner", map[string]string{"beta": resetSoon, "gamma": resetLater}, nil, "beta"},
		{"equal resets keep the list order", map[string]string{"beta": resetLater, "gamma": resetLater}, nil, "beta"},
		{"a reset that is not reported does not beat one that is", map[string]string{"gamma": resetLast}, nil, "gamma"},
		{"no reset reported keeps the list order", nil, nil, "beta"},
		{"a sooner token over the ceiling is not chosen", map[string]string{"beta": resetLater, "gamma": resetSoon}, map[string]float64{"gamma": 95}, "beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.seat("ccy-a", dirA, "alpha", "beta", "gamma")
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
