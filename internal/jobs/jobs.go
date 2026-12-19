// Package jobs holds the records of job seats: a seat started for one job, answering once and
// then gone (Plan 00029, point 3). It imports nothing of ccy, so it can be moved out whole.
//
// A job record is not a session record. It lives in a directory of its own, which a restore of
// sessions never reads, so a job is never resumed: the job's own deadline and reaper decide how
// it ends. The record is written before the seat starts, so a crash between the two leaves a
// record and no seat, never a seat nothing records.
package jobs

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// The states of a job record. A record is starting from before its seat starts until a later step
// moves it on; a failed one keeps its reason.
const (
	StateStarting = "starting"
	StateFailed   = "failed"
)

const (
	recordFile = "record.json"
	resultDir  = "result"
	// maxLimit is the longest deadline a job may be given: a job nobody waits on for a day is a
	// seat nobody answers for.
	maxLimit = 24 * time.Hour
	idBytes  = 8
)

var (
	kindPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	idPattern   = regexp.MustCompile(`^job-[0-9a-f]{16}$`)
)

// Record is one job.
type Record struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	JobFile   string    `json:"job_file"`
	InputsDir string    `json:"inputs_dir"`
	ResultDir string    `json:"result_dir"`
	Deadline  time.Time `json:"deadline"`
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
}

// Store is a directory of job records, one subdirectory per job: its record and its one
// writable result directory.
type Store struct {
	dir string
}

// NewStore returns the store kept in dir, which is made, owner only, when the first job is.
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// IDs is every job in the store, in name order. A store that does not exist yet has none.
func (s *Store) IDs() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if fsx.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("job store: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && idPattern.MatchString(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// Read is the record of job id. An id that is not one this store mints is refused before it is
// used as a path.
func (s *Store) Read(id string) (Record, error) {
	if !idPattern.MatchString(id) {
		return Record{}, fmt.Errorf("job store: %q is not a job id", id)
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(s.dir, id, recordFile)))
	if err != nil {
		return Record{}, fmt.Errorf("job store: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Record
	if err = dec.Decode(&r); err != nil {
		return Record{}, fmt.Errorf("job store: record of %s: %w", id, err)
	}
	if r.ID != id {
		return Record{}, fmt.Errorf("job store: record of %s names job %s", id, r.ID)
	}
	return r, nil
}

// write replaces the record of a job whose directory exists.
func (s *Store) write(r Record) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("job store: %w", err)
	}
	return fsx.WriteAtomic(filepath.Join(s.dir, r.ID, recordFile), "job record", raw, 0o600)
}

// create makes the job's directory and its result directory, both owner only, and writes the
// first record. A directory that already exists is a job already: it is refused, never reused.
func (s *Store) create(r Record) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("job store: %w", err)
	}
	if err := os.Mkdir(filepath.Join(s.dir, r.ID), 0o700); err != nil {
		return fmt.Errorf("job store: job %s: %w", r.ID, err)
	}
	if err := os.Mkdir(r.ResultDir, 0o700); err != nil {
		return fmt.Errorf("job store: %w", err)
	}
	return s.write(r)
}

// Starter starts the seat for a job whose record is already written.
type Starter interface {
	Start(ctx context.Context, r Record) error
}

// Request is what the one who asks for a job names.
type Request struct {
	Kind      string
	JobFile   string
	InputsDir string
	// Limit is how long the job may run, from now.
	Limit time.Duration
}

// Runner starts jobs: it checks the request, writes the record, then asks the Starter for the seat.
type Runner struct {
	Store   *Store
	Starter Starter
	// Now is the clock and Rand the source of ids; a test supplies both.
	Now  func() time.Time
	Rand io.Reader
}

// Start checks the request, writes the job's record, then starts its seat, and returns the job's
// id. A request that is not valid writes nothing. A seat that does not start leaves its record
// failed, with the reason, and the error names the job: it is a failed job, never silently retried.
func (r *Runner) Start(ctx context.Context, q Request) (string, error) {
	if err := validate(q); err != nil {
		return "", err
	}
	id, err := r.mint()
	if err != nil {
		return "", err
	}
	rec := Record{
		ID: id, Kind: q.Kind, JobFile: q.JobFile, InputsDir: q.InputsDir,
		ResultDir: filepath.Join(r.Store.dir, id, resultDir),
		Deadline:  r.Now().Add(q.Limit), State: StateStarting,
	}
	if err = r.Store.create(rec); err != nil {
		return "", err
	}
	if err = r.Starter.Start(ctx, rec); err != nil {
		rec.State, rec.Reason = StateFailed, err.Error()
		if writeErr := r.Store.write(rec); writeErr != nil {
			return "", errors.Join(fmt.Errorf("job %s did not start: %w", id, err), writeErr)
		}
		return "", fmt.Errorf("job %s did not start, its record is kept as failed: %w", id, err)
	}
	return id, nil
}

// mint is a new job id from the random source.
func (r *Runner) mint() (string, error) {
	b := make([]byte, idBytes)
	if _, err := io.ReadFull(r.Rand, b); err != nil {
		return "", fmt.Errorf("a job id could not be made: %w", err)
	}
	return "job-" + hex.EncodeToString(b), nil
}

// validate refuses a request that names no seat a job could be handed to safely: a kind that is
// not a plain word, a job file that is not a plain file, inputs that are not a plain directory,
// or a deadline that is not a bounded wait. A link is refused for both paths, so what a seat is
// told to read is what was named.
func validate(q Request) error {
	if !kindPattern.MatchString(q.Kind) {
		return fmt.Errorf("job kind %q is not a lower-case word of up to 32 letters, digits and hyphens", q.Kind)
	}
	if err := plain(q.JobFile, "job file", func(m os.FileMode) bool { return m.IsRegular() }, "a regular file"); err != nil {
		return err
	}
	if err := plain(q.InputsDir, "inputs directory", func(m os.FileMode) bool { return m.IsDir() }, "a directory"); err != nil {
		return err
	}
	if q.Limit <= 0 || q.Limit > maxLimit {
		return fmt.Errorf("the job's limit %s is not between 0 and %s", q.Limit, maxLimit)
	}
	return nil
}

// plain is a path that is absolute and, itself and not a link's target, of the wanted kind.
func plain(path, what string, ok func(os.FileMode) bool, want string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("the %s %q is not an absolute path", what, path)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("the %s: %w", what, err)
	}
	if !ok(info.Mode()) {
		return fmt.Errorf("the %s %q is not %s (a link is refused)", what, path, want)
	}
	return nil
}
