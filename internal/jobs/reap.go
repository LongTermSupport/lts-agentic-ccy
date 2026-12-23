package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Seat is what the reaper needs of a job's seat: stopped for good, session killed and container
// removed, whatever state it is in. It returns only once the seat is gone or says why it is not,
// and is safe to call again on a seat already gone.
type Seat interface {
	Stop(ctx context.Context, id string) error
}

// Reaper ends the jobs that never answered, or answered and were never ended (Plan 00029 Task
// 3.3). A job still starting or ending whose deadline has passed is stopped whatever the seat is
// doing and its record failed; nothing it wrote is kept, and a failed job whose result is still
// on disk has it removed on the next pass. There is one reaper per store: the re-read before a
// record is failed narrows, and does not close, the window between two reapers.
type Reaper struct {
	Store *Store
	Seat  Seat
	Now   func() time.Time
}

// Reap makes one pass over the store and returns the jobs it ended. A job that cannot be read or
// whose seat cannot be stopped is an error in the result, not a reason to leave the rest: a seat
// that cannot be stopped keeps its record open (starting or ending), so the next pass stops it
// again.
func (r *Reaper) Reap(ctx context.Context) ([]string, error) {
	if r.Store == nil || r.Seat == nil || r.Now == nil {
		return nil, errors.New("the job reaper is missing its store, seat or clock")
	}
	ids, err := r.Store.IDs()
	if err != nil {
		return nil, err
	}
	var reaped []string
	var failures []error
	for _, id := range ids {
		if err = ctx.Err(); err != nil {
			return reaped, errors.Join(append(failures, fmt.Errorf("reaping jobs stopped: %w", err))...)
		}
		done, err := r.reapOne(ctx, id)
		if err != nil {
			failures = append(failures, err)
		}
		if done {
			reaped = append(reaped, id)
		}
	}
	return reaped, errors.Join(failures...)
}

// reapOne ends job id if it is open and past its deadline, and says whether it did.
func (r *Reaper) reapOne(ctx context.Context, id string) (bool, error) {
	rec, err := r.Store.Read(id)
	if err != nil {
		return false, fmt.Errorf("job %s cannot be read, so its seat was not stopped and it was not reaped: %w", id, err)
	}
	if rec.State == StateFailed {
		return false, r.discard(id, rec)
	}
	if !open(rec) || r.Now().Before(rec.Deadline) {
		return false, nil
	}
	if err = r.Seat.Stop(ctx, id); err != nil {
		return false, fmt.Errorf("job %s is past its deadline and its seat could not be stopped, so its record stays open for the next pass: %w", id, err)
	}
	// A job that answered while its seat was being stopped is left as it is: the record is read
	// again, and only a job still open with the same deadline is failed. The record is failed
	// before the result goes, so a half-removed result is never beside a record that is not failed.
	now, err := r.Store.Read(id)
	if err != nil {
		return false, fmt.Errorf("job %s was stopped but its record could not be read again: %w", id, err)
	}
	if !open(now) || !now.Deadline.Equal(rec.Deadline) {
		return false, nil
	}
	rec.State = StateFailed
	rec.Reason = "no answer by its deadline; its seat was stopped and its result discarded"
	// A record is trusted for its id alone: only the job's own result directory is ever deleted.
	own := rec.ResultDir == filepath.Join(r.Store.dir, id, resultDir)
	if !own {
		rec.Reason += "; its record names a result directory that is not the job's own, which was left alone"
	}
	if err = r.Store.write(rec); err != nil {
		return false, fmt.Errorf("job %s was stopped but its record could not be failed: %w", id, err)
	}
	return true, r.discard(id, rec)
}

// discard removes the result of a failed job when it is the job's own directory, the one for the
// id it was found under, never one a record names. A failed job is never an answer, and nothing
// else marks a job failed and keeps its output for a person: a path that wants that must not use
// this state. A removal that failed is tried again on the next pass.
func (r *Reaper) discard(id string, rec Record) error {
	if rec.ResultDir != filepath.Join(r.Store.dir, id, resultDir) {
		return nil
	}
	if err := os.RemoveAll(rec.ResultDir); err != nil {
		return fmt.Errorf("job %s is failed, but its result could not be discarded: %w", id, err)
	}
	return nil
}

// open is a job that has not ended: its seat may still be running.
func open(rec Record) bool {
	return rec.State == StateStarting || rec.State == StateEnding
}
