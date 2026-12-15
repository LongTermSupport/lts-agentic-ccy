package tokenfailover

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// waiting is a session on alpha at its limit, with beta and gamma both noted out of usage: beta
// until a late reset, gamma until an early one.
type waiting struct {
	r           *rig
	early, late int64
}

func newWaiting(t *testing.T) waiting {
	t.Helper()

	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta", "gamma")
	r.snapshot(dirA, 100)

	w := waiting{r: r, early: r.clock + 1800, late: r.clock + 3600}
	r.put(filepath.Join(r.base, "token-failover", "exhausted", "beta"), strconv.FormatInt(w.late, 10)+"\n")
	r.put(filepath.Join(r.base, "token-failover", "exhausted", "gamma"), strconv.FormatInt(w.early, 10)+"\n")

	return w
}

// waitingSession is the one session the waiting tests limit.
const waitingSession = "ccy-a"

// recorded is what the waiting mark of the waiting session holds, empty when there is none.
func (w waiting) recorded(t *testing.T) string {
	t.Helper()

	data, err := rootfs.ReadFile(filepath.Join(w.r.base, "token-failover", "waiting", waitingSession))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}

	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(data))
}

func TestAnEmptyRangeRecordsTheEarliestResetAndExitsAsToday(t *testing.T) {
	w := newWaiting(t)

	res := w.r.run()
	if res.code != 1 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a NO-HEADROOM ") {
		t.Fatalf("an empty range exits as it always did: %+v", res)
	}

	want := time.Unix(w.early, 0).UTC().Format(time.RFC3339)
	if !strings.Contains(res.line("ccy-a"), want) {
		t.Fatalf("the line must name the earliest reset %s: %q", want, res.line("ccy-a"))
	}

	if got := w.recorded(t); got != strconv.FormatInt(w.early, 10) {
		t.Fatalf("the wait records the earliest reset %d, not %q", w.early, got)
	}
}

func TestARunBeforeTheResetDoesNothing(t *testing.T) {
	w := newWaiting(t)
	w.r.run()

	w.r.clock += 600

	res := w.r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a WAITING ") {
		t.Fatalf("a run before the reset waits and exits 0: %+v", res)
	}

	if len(w.r.killed) != 0 || len(w.r.restores) != 0 {
		t.Fatalf("a wait must change nothing: killed %v, restores %v", w.r.killed, w.r.restores)
	}
}

func TestARunAfterTheResetMovesTheSession(t *testing.T) {
	w := newWaiting(t)
	w.r.run()

	w.r.clock = w.early + 60
	w.r.setUsage(map[string]float64{"gamma": 10})
	w.r.onRestore = func() { w.r.restoreOnto("gamma") }

	res := w.r.run()
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") || w.r.tokenOf("ccy-a") != "gamma" {
		t.Fatalf("after the reset the session moves to the token that came back: %+v", res)
	}
}

func TestAMoveEndsTheWait(t *testing.T) {
	w := newWaiting(t)
	w.r.run()

	w.r.clock = w.early + 60
	w.r.setUsage(map[string]float64{"gamma": 10})
	w.r.onRestore = func() { w.r.restoreOnto("gamma") }
	w.r.run()

	if got := w.recorded(t); got != "" {
		t.Fatalf("the wait must be gone once the session moved: %q", got)
	}
}
