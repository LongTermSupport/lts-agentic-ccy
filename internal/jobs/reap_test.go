package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// seatStopper is a fake Seat: the jobs it was asked to stop, and what stopping them does.
type seatStopper struct {
	stopped []string
	err     error
}

func (s *seatStopper) Stop(_ context.Context, id string) error {
	s.stopped = append(s.stopped, id)
	return s.err
}

// reapRig is a rig whose one job was started with a seat that answers nothing, and a reaper
// whose clock the test sets.
type reapRig struct {
	*rig
	id    string
	seat  *seatStopper
	reap  *Reaper
	clock time.Time
}

func newReapRig(t *testing.T) *reapRig {
	t.Helper()
	r := newRig(t)
	id, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	rec, err := r.run.Store.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	rr := &reapRig{rig: r, id: id, seat: &seatStopper{}, clock: rec.Deadline}
	rr.reap = &Reaper{Store: r.run.Store, Seat: rr.seat, Now: func() time.Time { return rr.clock }}
	return rr
}

func (r *reapRig) record() Record {
	r.t.Helper()
	rec, err := r.run.Store.Read(r.id)
	if err != nil {
		r.t.Fatal(err)
	}
	return rec
}

// A job at or past its deadline that never answered has its seat stopped and its record failed
// with a reason; a job before its deadline is left alone.
func TestAJobPastItsDeadlineIsStoppedAndFailed(t *testing.T) {
	r := newReapRig(t)
	r.clock = r.clock.Add(-time.Second)
	if reaped, err := r.reap.Reap(context.Background()); err != nil || len(reaped) != 0 || len(r.seat.stopped) != 0 {
		t.Fatalf("a job before its deadline was touched: %v %v %v", reaped, err, r.seat.stopped)
	}
	r.clock = r.clock.Add(time.Second)
	reaped, err := r.reap.Reap(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reaped, []string{r.id}) || !slices.Equal(r.seat.stopped, []string{r.id}) {
		t.Fatalf("reaped %v stopped %v", reaped, r.seat.stopped)
	}
	rec := r.record()
	if rec.State != StateFailed || !strings.Contains(rec.Reason, "deadline") {
		t.Fatalf("record %+v", rec)
	}
}

// A reaped job's result is discarded: what a seat that missed its deadline wrote is not an answer.
func TestAReapedJobsResultIsDiscarded(t *testing.T) {
	r := newReapRig(t)
	rec := r.record()
	late := filepath.Join(rec.ResultDir, "late.txt")
	if err := os.WriteFile(late, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reap.Reap(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rec.ResultDir); !os.IsNotExist(err) {
		t.Fatalf("the result directory is still there: %v", err)
	}
}

// A seat that cannot be stopped is a loud error and its record stays starting, so the next pass
// stops it again; the record never claims a seat gone that is not.
func TestASeatThatCannotBeStoppedIsRetried(t *testing.T) {
	r := newReapRig(t)
	r.seat.err = errors.New("engine busy")
	if _, err := r.reap.Reap(context.Background()); err == nil || !strings.Contains(err.Error(), r.id) {
		t.Fatalf("err %v, want the job named", err)
	}
	if rec := r.record(); rec.State != StateStarting {
		t.Fatalf("record %+v", rec)
	}
	if _, err := os.Stat(r.record().ResultDir); err != nil {
		t.Fatalf("the result directory went with a seat still running: %v", err)
	}
	r.seat.err = nil
	if reaped, err := r.reap.Reap(context.Background()); err != nil || len(reaped) != 1 {
		t.Fatalf("second pass: %v %v", reaped, err)
	}
}

// A failed job is not reaped again.
func TestAFailedJobIsNotReapedAgain(t *testing.T) {
	r := newReapRig(t)
	if _, err := r.reap.Reap(context.Background()); err != nil {
		t.Fatal(err)
	}
	if reaped, err := r.reap.Reap(context.Background()); err != nil || len(reaped) != 0 || len(r.seat.stopped) != 1 {
		t.Fatalf("reaped %v %v stopped %v", reaped, err, r.seat.stopped)
	}
}

// A record whose result directory is not the job's own is never deleted from: the seat is
// stopped, the record failed, and nothing outside the job's directory is touched.
func TestAResultDirectoryOutsideTheJobIsLeftAlone(t *testing.T) {
	r := newReapRig(t)
	outside := filepath.Join(filepath.Dir(r.run.Store.dir), "precious")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := r.record()
	rec.ResultDir = outside
	if err := r.run.Store.write(rec); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reap.Reap(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("a file outside the job was removed: %v", err)
	}
	got := r.record()
	if got.State != StateFailed || !strings.Contains(got.Reason, "result directory") {
		t.Fatalf("record %+v", got)
	}
}

// One unreadable record does not stop the others from being reaped, and is reported.
func TestAnUnreadableRecordIsReportedAndTheRestReaped(t *testing.T) {
	r := newReapRig(t)
	bad := filepath.Join(r.run.Store.dir, "job-ffffffffffffffff")
	if err := os.Mkdir(bad, 0o700); err != nil {
		t.Fatal(err)
	}
	reaped, err := r.reap.Reap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "job-ffffffffffffffff") || !strings.Contains(err.Error(), "seat was not stopped") {
		t.Fatalf("err %v, want the unreadable job named", err)
	}
	if !slices.Equal(reaped, []string{r.id}) {
		t.Fatalf("reaped %v", reaped)
	}
}

// A cancelled context stops the pass.
func TestACancelledContextStopsTheReaper(t *testing.T) {
	r := newReapRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.reap.Reap(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if len(r.seat.stopped) != 0 {
		t.Fatalf("stopped %v", r.seat.stopped)
	}
}

// A job that answers while its seat is being stopped is left as it answered: not failed, its
// result not removed.
func TestAJobThatAnswersWhileItsSeatIsStoppedIsLeftAlone(t *testing.T) {
	r := newReapRig(t)
	rec := r.record()
	keep := filepath.Join(rec.ResultDir, "answer.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.reap.Seat = answeringSeat{store: r.run.Store, rec: rec}
	reaped, err := r.reap.Reap(context.Background())
	if err != nil || len(reaped) != 0 {
		t.Fatalf("reaped %v %v", reaped, err)
	}
	if got := r.record(); got.State != "answered" {
		t.Fatalf("record %+v", got)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("the answer was removed: %v", err)
	}
}

// answeringSeat records an answer in the job as it is stopped.
type answeringSeat struct {
	store *Store
	rec   Record
}

func (a answeringSeat) Stop(context.Context, string) error {
	a.rec.State = "answered"
	return a.store.write(a.rec)
}

// An ending job past the deadline its end was given is reaped like a starting one, and only a
// starting job can be moved to ending.
func TestAnEndingJobPastItsEndDeadlineIsReaped(t *testing.T) {
	r := newReapRig(t)
	by := r.clock.Add(-time.Minute)
	if err := r.run.Store.Ending(r.id, by.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if reaped, err := r.reap.Reap(context.Background()); err != nil || len(reaped) != 0 {
		t.Fatalf("an ending job before its end deadline was reaped: %v %v", reaped, err)
	}
	r.clock = by.Add(2 * time.Hour)
	if reaped, err := r.reap.Reap(context.Background()); err != nil || len(reaped) != 1 {
		t.Fatalf("reaped %v %v", reaped, err)
	}
	if err := r.run.Store.Ending(r.id, r.clock); err == nil {
		t.Fatal("a failed job was moved to ending")
	}
}

// A reaper missing its parts is an error, not a nil call.
func TestAReaperWithoutItsPartsIsRefused(t *testing.T) {
	r := newReapRig(t)
	r.reap.Seat = nil
	if _, err := r.reap.Reap(context.Background()); err == nil {
		t.Fatal("a reaper with no seat ran")
	}
}

// A failed job whose result is still on disk has it removed on a later pass, so what an
// untrusted seat wrote does not sit there; a result directory that is not the job's own is not
// touched.
func TestAFailedJobsLeftoverResultIsRemoved(t *testing.T) {
	r := newReapRig(t)
	rec := r.record()
	rec.State = StateFailed
	if err := r.run.Store.write(rec); err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(rec.ResultDir, "left.txt")
	if err := os.WriteFile(left, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reap.Reap(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rec.ResultDir); !os.IsNotExist(err) {
		t.Fatalf("the failed job's result is still there: %v", err)
	}
	if len(r.seat.stopped) != 0 {
		t.Fatalf("a failed job's seat was stopped again: %v", r.seat.stopped)
	}
}

// A record that cannot be read once the seat is stopped is an error and the job is not failed.
func TestARecordLostWhileTheSeatIsStoppedIsReported(t *testing.T) {
	r := newReapRig(t)
	r.reap.Seat = losingSeat{path: filepath.Join(r.run.Store.dir, r.id, recordFile)}
	reaped, err := r.reap.Reap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "read again") || len(reaped) != 0 {
		t.Fatalf("reaped %v err %v", reaped, err)
	}
}

// losingSeat removes the job's record as the seat is stopped.
type losingSeat struct{ path string }

func (l losingSeat) Stop(context.Context, string) error { return os.Remove(l.path) }

// A record that names another job is refused, and nothing is removed for it: a failed job's
// result is only ever removed under the id it was found under.
func TestARecordNamingAnotherJobRemovesNothing(t *testing.T) {
	r := newReapRig(t)
	other := "job-00000000000000ff"
	otherResult := filepath.Join(r.run.Store.dir, other, resultDir)
	if err := os.MkdirAll(otherResult, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(otherResult, "answer.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	liar := r.record()
	liar.ID, liar.State, liar.ResultDir = other, StateFailed, otherResult
	if err := r.run.Store.write(liar); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(r.run.Store.dir, other, recordFile), filepath.Join(r.run.Store.dir, r.id, recordFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reap.Reap(context.Background()); err == nil || !strings.Contains(err.Error(), "names job") {
		t.Fatalf("err %v, want the mismatch named", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("another job's result was removed: %v", err)
	}
}
