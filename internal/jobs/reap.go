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
// removed, whatever state it is in. It returns only once the seat is gone or says why it is not.
type Seat interface {
	Stop(ctx context.Context, id string) error
}

// Reaper ends the jobs that never answered (Plan 00029 Task 3.3). A job whose deadline has
// passed is stopped whatever the seat is doing and its record failed; nothing it wrote is kept.
type Reaper struct {
	Store *Store
	Seat  Seat
	Now   func() time.Time
}

// Reap makes one pass over the store and returns the jobs it ended. A job that cannot be read or
// whose seat cannot be stopped is an error in the result, not a reason to leave the rest: a seat
// that cannot be stopped keeps its record starting, so the next pass stops it again.
func (r *Reaper) Reap(ctx context.Context) ([]string, error) {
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

// reapOne ends job id if it is starting and past its deadline, and says whether it did.
func (r *Reaper) reapOne(ctx context.Context, id string) (bool, error) {
	rec, err := r.Store.Read(id)
	if err != nil {
		return false, fmt.Errorf("job %s cannot be read, so it was not reaped: %w", id, err)
	}
	if rec.State != StateStarting || r.Now().Before(rec.Deadline) {
		return false, nil
	}
	if err = r.Seat.Stop(ctx, id); err != nil {
		return false, fmt.Errorf("job %s is past its deadline and its seat could not be stopped, so its record stays starting: %w", id, err)
	}
	rec.State = StateFailed
	rec.Reason = "no answer by its deadline; its seat was stopped and its result discarded"
	// A record is trusted for its id alone: only the job's own result directory is ever deleted.
	if rec.ResultDir == filepath.Join(r.Store.dir, id, resultDir) {
		if err = os.RemoveAll(rec.ResultDir); err != nil {
			return false, fmt.Errorf("job %s: its result could not be discarded: %w", id, err)
		}
	} else {
		rec.Reason += "; its record names a result directory that is not the job's own, which was left alone"
	}
	if err = r.Store.write(rec); err != nil {
		return false, fmt.Errorf("job %s was stopped but its record could not be failed: %w", id, err)
	}
	return true, nil
}
