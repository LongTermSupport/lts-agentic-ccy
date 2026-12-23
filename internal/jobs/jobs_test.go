package jobs

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var epoch = time.Unix(1_000_000, 0)

// seatFake is a Starter that records what the store held when it was called.
type seatFake struct {
	store *Store
	err   error
	seen  *Record
}

func (f *seatFake) Start(_ context.Context, r Record) error {
	got, err := f.store.Read(r.ID)
	if err != nil {
		return err
	}
	f.seen = &got
	return f.err
}

// rig is a runner over a temporary store with a job file and an inputs directory made.
type rig struct {
	t      *testing.T
	dir    string
	file   string
	inputs string
	fake   *seatFake
	run    *Runner
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root := t.TempDir()
	r := &rig{t: t, dir: filepath.Join(root, "jobs"), file: filepath.Join(root, "job.txt"), inputs: filepath.Join(root, "in")}
	if err := os.WriteFile(r.file, []byte("read the item"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.inputs, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewStore(r.dir)
	r.fake = &seatFake{store: store}
	r.run = &Runner{
		Store: store, Starter: r.fake, Now: func() time.Time { return epoch },
		Rand: bytes.NewReader(counting(256)),
	}
	return r
}

// counting is n bytes 0, 1, 2, ... so that no two successive ids are alike.
func counting(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func (r *rig) request() Request {
	return Request{Kind: "mail-reader", JobFile: r.file, InputsDir: r.inputs, Limit: 10 * time.Minute}
}

// ids is every job id in the store; a store that cannot be listed fails the test.
func (r *rig) ids() []string {
	r.t.Helper()
	ids, err := r.run.Store.IDs()
	if err != nil {
		r.t.Fatal(err)
	}
	return ids
}

// The record is on disk, in the starting state, before the starter is called: a crash between
// the two leaves a record and no seat, never a seat with no record.
func TestTheRecordIsWrittenBeforeTheSeatStarts(t *testing.T) {
	r := newRig(t)
	id, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	if r.fake.seen == nil {
		t.Fatal("the starter was not called")
	}
	if r.fake.seen.State != StateStarting || r.fake.seen.ID != id {
		t.Fatalf("the starter saw %+v, want the starting record of %s", *r.fake.seen, id)
	}
	jobFile, inputs, result := Paths(r.dir, id)
	if r.fake.seen.Kind != "mail-reader" || r.fake.seen.JobFile != jobFile || r.fake.seen.InputsDir != inputs || r.fake.seen.ResultDir != result {
		t.Fatalf("the record names the store's own copies, not the request's files: %+v", *r.fake.seen)
	}
	if want := epoch.Add(10 * time.Minute); !r.fake.seen.Deadline.Equal(want) {
		t.Fatalf("deadline %v, want %v", r.fake.seen.Deadline, want)
	}
	info, err := os.Stat(r.fake.seen.ResultDir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("the result directory is made, owner only: %v %v", info, err)
	}
}

// A seat that cannot be started is a failed job, kept and reported, never a silent retry.
func TestAStarterFailureKeepsAFailedRecordAndNamesTheJob(t *testing.T) {
	r := newRig(t)
	r.fake.err = errors.New("no engine")
	id, err := r.run.Start(context.Background(), r.request())
	if err == nil || id != "" {
		t.Fatalf("id %q err %v, want a failure and no id", id, err)
	}
	ids := r.ids()
	if len(ids) != 1 {
		t.Fatalf("ids %v, want the one failed record kept", ids)
	}
	if !strings.Contains(err.Error(), ids[0]) || !strings.Contains(err.Error(), "no engine") {
		t.Fatalf("the error names the job and the cause: %v", err)
	}
	rec, readErr := r.run.Store.Read(ids[0])
	if readErr != nil || rec.State != StateFailed || !strings.Contains(rec.Reason, "no engine") {
		t.Fatalf("record %+v %v, want failed with the reason", rec, readErr)
	}
}

// Nothing is written for a request that is not valid.
func TestAnInvalidRequestWritesNothing(t *testing.T) {
	cases := map[string]func(r *rig, q *Request){
		"empty kind":              func(_ *rig, q *Request) { q.Kind = "" },
		"kind with a slash":       func(_ *rig, q *Request) { q.Kind = "a/b" },
		"upper-case kind":         func(_ *rig, q *Request) { q.Kind = "Mail" },
		"relative job file":       func(_ *rig, q *Request) { q.JobFile = "job.txt" },
		"missing job file":        func(r *rig, q *Request) { q.JobFile = filepath.Join(r.inputs, "nope") },
		"job file is a directory": func(r *rig, q *Request) { q.JobFile = r.inputs },
		"relative inputs":         func(_ *rig, q *Request) { q.InputsDir = "in" },
		"inputs is a file":        func(r *rig, q *Request) { q.InputsDir = r.file },
		"no limit":                func(_ *rig, q *Request) { q.Limit = 0 },
		"limit over a day":        func(_ *rig, q *Request) { q.Limit = 25 * time.Hour },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			q := r.request()
			mutate(r, &q)
			if id, err := r.run.Start(context.Background(), q); err == nil || id != "" {
				t.Fatalf("id %q err %v, want a refusal", id, err)
			}
			if r.fake.seen != nil {
				t.Fatal("the starter ran for an invalid request")
			}
			if ids := r.ids(); len(ids) != 0 {
				t.Fatalf("records %v written for an invalid request", ids)
			}
		})
	}
}

// A link in a parent directory, and a ".." segment, are refused for both paths: the path a seat is
// told to read is the one named, as of the request.
func TestALinkInAParentAndADotDotAreRefused(t *testing.T) {
	r := newRig(t)
	root := filepath.Dir(r.file)
	linkToRoot := filepath.Join(filepath.Dir(root), "linked-root")
	if err := os.Symlink(root, linkToRoot); err != nil {
		t.Fatal(err)
	}
	const plainest, linked = "plainest form", "has a link in it"
	cases := map[string]struct {
		mutate func(q *Request)
		why    string
	}{
		"link in the job file's parent":   {func(q *Request) { q.JobFile = filepath.Join(linkToRoot, "job.txt") }, linked},
		"link in the inputs' parent":      {func(q *Request) { q.InputsDir = filepath.Join(linkToRoot, "in") }, linked},
		"dot-dot in the job file":         {func(q *Request) { q.JobFile = root + "/in/../job.txt" }, plainest},
		"dot-dot in the inputs directory": {func(q *Request) { q.InputsDir = root + "/in/../in" }, plainest},
		"repeated slash":                  {func(q *Request) { q.JobFile = root + "//job.txt" }, plainest},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			q := r.request()
			c.mutate(&q)
			_, err := r.run.Start(context.Background(), q)
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("err %v, want a refusal that says %q", err, c.why)
			}
			if ids := r.ids(); len(ids) != 0 {
				t.Fatalf("records %v written", ids)
			}
		})
	}
}

// A job that cannot be fully made leaves no half job: an empty directory would be listed and could
// not be read. Two ways it fails after its directory exists: the result directory cannot be made
// (its parent is missing), and the record cannot be written (a directory is where it goes).
func TestAJobThatCannotBeMadeLeavesNothingBehind(t *testing.T) {
	const id = "job-0001020304050607"
	cases := map[string]func(dir string) string{
		"the result directory cannot be made": func(dir string) string { return filepath.Join(dir, id, "missing", "result") },
		"the record cannot be written":        func(dir string) string { return filepath.Join(dir, id, recordFile) },
	}
	for name, resultAt := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			rec := Record{ID: id, ResultDir: resultAt(r.dir), State: StateStarting}
			if err := r.run.Store.create(rec, nil); err == nil {
				t.Fatal("a job that could not be made was made")
			}
			if ids := r.ids(); len(ids) != 0 {
				t.Fatalf("a half job is left: %v", ids)
			}
		})
	}
}

// A store directory whose mode lets the group or others in is refused, not trusted.
func TestAWideStoreDirectoryIsRefused(t *testing.T) {
	fsys := fstest.MapFS{
		"wide": {Mode: fs.ModeDir | 0o750}, "open": {Mode: fs.ModeDir | 0o755}, "own": {Mode: fs.ModeDir | 0o700},
	}
	for name, wantErr := range map[string]bool{"wide": true, "open": true, "own": false} {
		info, err := fs.Stat(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		if err = ownerOnly(name, info); (err != nil) != wantErr {
			t.Errorf("%s: err %v, want an error: %v", name, err, wantErr)
		}
	}
}

// A job file that is a link is refused: the file a seat is told to read is the one named.
func TestAJobFileThatIsALinkIsRefused(t *testing.T) {
	r := newRig(t)
	link := filepath.Join(filepath.Dir(r.file), "link.txt")
	if err := os.Symlink(r.file, link); err != nil {
		t.Fatal(err)
	}
	q := r.request()
	q.JobFile = link
	if _, err := r.run.Start(context.Background(), q); err == nil {
		t.Fatal("a link was accepted as the job file")
	}
}

// A random source that fails makes no record: an id that cannot be minted is no job.
func TestAnIDThatCannotBeMintedWritesNothing(t *testing.T) {
	r := newRig(t)
	r.run.Rand = bytes.NewReader(nil)
	if _, err := r.run.Start(context.Background(), r.request()); err == nil {
		t.Fatal("a job started with no id")
	}
	if ids := r.ids(); len(ids) != 0 {
		t.Fatalf("records %v", ids)
	}
}

// Two jobs get two ids, and an id is never reused.
func TestIDsAreDistinct(t *testing.T) {
	r := newRig(t)
	a, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("both jobs are %s", a)
	}
}

// An id that is already a record is never used again: the job refuses and the first record stays.
func TestAnIDInUseIsNeverReused(t *testing.T) {
	r := newRig(t)
	first, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	r.run.Rand = bytes.NewReader(counting(256)) // the same bytes: the same id
	if _, err = r.run.Start(context.Background(), r.request()); err == nil {
		t.Fatal("an id in use was reused")
	}
	rec, err := r.run.Store.Read(first)
	if err != nil || rec.State != StateStarting {
		t.Fatalf("the first record is intact: %+v %v", rec, err)
	}
}

// An id from outside the store is never used as a path.
func TestReadRefusesAnIDThatIsNotOurs(t *testing.T) {
	r := newRig(t)
	for _, id := range []string{"", "..", "../x", "job-ZZ", "a/b", "job-" + strings.Repeat("a", 64)} {
		if _, err := r.run.Store.Read(id); err == nil {
			t.Errorf("Read(%q) was accepted", id)
		}
	}
}

// The job file and the inputs are copied into the store, owner only, and the seat sees the
// copies: later changes to the caller's files do not reach it, and a link in the inputs is refused
// with nothing left behind.
func TestTheJobFileAndInputsAreCopiedIntoTheStore(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(filepath.Join(r.inputs, "one.txt"), []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(r.inputs, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.inputs, "sub", "two.txt"), []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := r.run.Start(context.Background(), r.request())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(r.inputs, "one.txt"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	jobFile, inputs, _ := Paths(r.dir, id)
	for path, want := range map[string]string{jobFile: "read the item", filepath.Join(inputs, "one.txt"): "first", filepath.Join(inputs, "sub", "two.txt"): "second"} {
		got, readErr := os.ReadFile(filepath.Clean(path))
		if readErr != nil || string(got) != want {
			t.Fatalf("%s holds %q (%v), want %q", path, got, readErr, want)
		}
		info, statErr := os.Stat(path)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s is %v (%v), want owner only", path, info, statErr)
		}
	}
}

func TestALinkInTheInputsIsRefusedAndLeavesNothingBehind(t *testing.T) {
	r := newRig(t)
	if err := os.Symlink(r.file, filepath.Join(r.inputs, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run.Start(context.Background(), r.request()); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("err %v", err)
	}
	if ids := r.ids(); len(ids) != 0 {
		t.Fatalf("a half job is left: %v", ids)
	}
}
