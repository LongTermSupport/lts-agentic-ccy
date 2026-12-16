package restartvm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
)

// fakeWinder answers each session as compacted unless the test names a reason it did not.
type fakeWinder struct {
	failed map[string]string
	asked  [][]string
}

func (f *fakeWinder) CompactAll(_ context.Context, ids []string) []restartvm.Result {
	f.asked = append(f.asked, ids)
	out := make([]restartvm.Result, len(ids))
	for i, id := range ids {
		out[i] = restartvm.Result{Session: id, Compacted: true}
		if why, bad := f.failed[id]; bad {
			out[i] = restartvm.Result{Session: id, Reason: why}
		}
	}
	return out
}

// fakeRebooter records that a reboot was asked for and can refuse it.
type fakeRebooter struct {
	calls int
	err   error
}

func (f *fakeRebooter) Reboot(context.Context) error {
	f.calls++
	return f.err
}

func twoSessions() restartvm.Planned {
	return restartvm.Plan([]restartvm.Session{ready("s-a", restartvm.Container), ready("s-b", restartvm.LXC)})
}

func TestEverySessionCompactedReachesTheReboot(t *testing.T) {
	winder, reboot := &fakeWinder{}, &fakeRebooter{}

	rows, err := restartvm.RunToReboot(context.Background(), twoSessions(), winder, reboot)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if reboot.calls != 1 {
		t.Fatalf("reboot calls = %d, want 1", reboot.calls)
	}
	if len(winder.asked) != 1 || len(winder.asked[0]) != 2 {
		t.Fatalf("winder asked %v, want one call with both sessions", winder.asked)
	}
	for _, r := range rows {
		if !r.Compacted {
			t.Fatalf("row %+v, want compacted", r)
		}
	}
}

func TestOneSessionNotCompactedStopsBeforeTheRebootAndNamesIt(t *testing.T) {
	winder := &fakeWinder{failed: map[string]string{"s-b": "its compaction could not be read"}}
	reboot := &fakeRebooter{}

	rows, err := restartvm.RunToReboot(context.Background(), twoSessions(), winder, reboot)

	if !errors.Is(err, restartvm.ErrNotCompacted) {
		t.Fatalf("err = %v, want ErrNotCompacted", err)
	}
	if reboot.calls != 0 {
		t.Fatalf("reboot calls = %d, want 0: the barrier makes the reboot unreachable", reboot.calls)
	}
	if len(rows) != 2 || rows[1].Session != "s-b" || rows[1].Compacted || rows[1].Reason == "" {
		t.Fatalf("rows = %+v, want s-b named as not compacted with its reason", rows)
	}
}

func TestABlockedPlanTouchesNothing(t *testing.T) {
	bad := ready("s-bad", restartvm.Container)
	bad.Screen = restartvm.ScreenBusy
	winder, reboot := &fakeWinder{}, &fakeRebooter{}

	rows, err := restartvm.RunToReboot(context.Background(), restartvm.Plan([]restartvm.Session{bad}), winder, reboot)

	if !errors.Is(err, restartvm.ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	if len(winder.asked) != 0 || reboot.calls != 0 || len(rows) != 0 {
		t.Fatalf("a blocked plan changed something: asked %v, reboots %d, rows %v", winder.asked, reboot.calls, rows)
	}
}

func TestAnEmptyPlanHasNothingToDo(t *testing.T) {
	winder, reboot := &fakeWinder{}, &fakeRebooter{}

	rows, err := restartvm.RunToReboot(context.Background(), restartvm.Plan(nil), winder, reboot)

	if !errors.Is(err, restartvm.ErrNothingToRestart) {
		t.Fatalf("err = %v, want ErrNothingToRestart", err)
	}
	if len(winder.asked) != 0 || reboot.calls != 0 || len(rows) != 0 {
		t.Fatalf("an empty plan changed something")
	}
}

func TestARefusedRebootIsReturnedAfterEverySessionCompacted(t *testing.T) {
	refusal := errors.New("polkit refuses an unattended reboot")
	winder, reboot := &fakeWinder{}, &fakeRebooter{err: refusal}

	rows, err := restartvm.RunToReboot(context.Background(), twoSessions(), winder, reboot)

	if !errors.Is(err, refusal) {
		t.Fatalf("err = %v, want the reboot's own refusal", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want both sessions still reported as compacted", rows)
	}
}

func TestAWinderThatSilentlyDropsASessionIsNotAPass(t *testing.T) {
	reboot := &fakeRebooter{}

	rows, err := restartvm.RunToReboot(context.Background(), twoSessions(), droppingWinder{}, reboot)

	if !errors.Is(err, restartvm.ErrNotCompacted) {
		t.Fatalf("err = %v, want ErrNotCompacted: a session with no answer did not compact", err)
	}
	if reboot.calls != 0 {
		t.Fatalf("reboot calls = %d, want 0", reboot.calls)
	}
	if len(rows) != 2 || rows[1].Compacted || rows[1].Reason == "" {
		t.Fatalf("rows = %+v, want the unanswered session named as not compacted", rows)
	}
}

// droppingWinder answers only the first session it is asked about.
type droppingWinder struct{}

func (droppingWinder) CompactAll(_ context.Context, ids []string) []restartvm.Result {
	return []restartvm.Result{{Session: ids[0], Compacted: true}}
}
