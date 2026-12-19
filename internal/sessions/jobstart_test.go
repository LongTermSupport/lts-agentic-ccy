package sessions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/jobs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// jobHost is a host with a job file and an inputs directory, and the job store of its state.
type jobHost struct {
	*harness
	file, inputs, store string
}

func newJobHost(t *testing.T) *jobHost {
	t.Helper()
	h := newHarness(t)
	j := &jobHost{
		harness: h, file: filepath.Join(h.root, "job.txt"), inputs: filepath.Join(h.root, "in"),
		store: filepath.Join(h.env["CCY_STATE_DIR"], "jobs"),
	}
	if err := os.WriteFile(j.file, []byte("read the item"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(j.inputs, 0o700); err != nil {
		t.Fatal(err)
	}
	return j
}

func (j *jobHost) args(extra ...string) []string {
	return append([]string{"job-start", "--kind", "mail-reader", "--job-file", j.file, "--inputs", j.inputs}, extra...)
}

// Until the seat's configuration is built (Plan 00029 Task 3.4) no seat is started: the verb says
// so, exits 1 and prints no job id, and the job it made is kept as a failed record that names
// why, so nothing about the start is silent.
func TestJobStartWithNoSeatToStartKeepsAFailedRecord(t *testing.T) {
	j := newJobHost(t)
	exitCodeIs(t, j.run(j.args()...), 1, j.harness)
	if j.stdout() != "" {
		t.Fatalf("stdout %q: no job id is printed for a job that did not start", j.stdout())
	}
	contains(t, "why", j.stderr(), "ERROR: job job-", "did not start", "Task 3.4")
	ids, err := jobs.NewStore(j.store).IDs()
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids %v %v, want one kept record", ids, err)
	}
	rec, err := jobs.NewStore(j.store).Read(ids[0])
	if err != nil || rec.State != jobs.StateFailed || rec.Kind != "mail-reader" {
		t.Fatalf("record %+v %v", rec, err)
	}
	if want := j.clock.Add(15 * time.Minute); !rec.Deadline.Equal(want) {
		t.Fatalf("deadline %v, want the default 15 minutes: %v", rec.Deadline, want)
	}
}

// The way the verb is called is checked before anything is written.
func TestJobStartRefusesWhatItIsNotGiven(t *testing.T) {
	j := newJobHost(t)
	for name, args := range map[string][]string{
		"no arguments":       {"job-start"},
		"no kind":            {"job-start", "--job-file", j.file, "--inputs", j.inputs},
		"no job file":        {"job-start", "--kind", "k", "--inputs", j.inputs},
		"no inputs":          {"job-start", "--kind", "k", "--job-file", j.file},
		"unknown flag":       j.args("--seat", "x"),
		"flag with no value": j.args("--limit"),
		"limit not a time":   j.args("--limit", "soon"),
		"a bare word":        j.args("extra"),
	} {
		t.Run(name, func(t *testing.T) {
			j := newJobHost(t)
			exitCodeIs(t, j.run(args...), term.ExitUsage, j.harness)
			if _, err := os.Stat(j.store); !os.IsNotExist(err) {
				t.Fatalf("a job store was made for a usage mistake: %v", err)
			}
		})
	}
}

// A request the jobs package refuses is a usage mistake too, and writes nothing.
func TestJobStartRefusesAnInvalidJob(t *testing.T) {
	j := newJobHost(t)
	exitCodeIs(t, j.run("job-start", "--kind", "Mail", "--job-file", j.file, "--inputs", j.inputs), 1, j.harness)
	contains(t, "kind", j.stderr(), "job kind")
	if _, err := os.Stat(j.store); !os.IsNotExist(err) {
		t.Fatalf("a store was made for an invalid job: %v", err)
	}
}

// A job record is never resumed: a restore does not read the jobs directory, so a job a restore
// meets is none of its business, and it leaves the record as it was.
func TestARestoreLeavesAJobRecordAlone(t *testing.T) {
	h := staleHost(t)
	store := jobs.NewStore(filepath.Join(h.env["CCY_STATE_DIR"], "jobs"))
	file, inputs := filepath.Join(h.root, "job.txt"), filepath.Join(h.root, "jin")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(inputs, 0o700); err != nil {
		t.Fatal(err)
	}
	run := &jobs.Runner{Store: store, Starter: noSeat{}, Now: func() time.Time { return h.clock }, Rand: strings.NewReader("12345678")}
	id, err := run.Start(context.Background(), jobs.Request{Kind: "k", JobFile: file, InputsDir: inputs, Limit: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	// The same restore on a host with no job is what this one must match, in its exit and its words.
	bare := staleHost(t)
	want := bare.run("restore")
	if got := h.run("restore"); got != want {
		t.Fatalf("restore exits %d with a job record and %d without one", got, want)
	}
	if h.stdout() != bare.stdout() || strings.Contains(h.stderr()+h.stdout(), id) {
		t.Fatalf("the restore noticed the job:\n%s%s\nwithout one:\n%s%s", h.stdout(), h.stderr(), bare.stdout(), bare.stderr())
	}
	rec, err := store.Read(id)
	if err != nil || rec.State != jobs.StateStarting {
		t.Fatalf("the job record is as it was: %+v %v", rec, err)
	}
}

// noSeat is a Starter that starts nothing and succeeds, so a record stays starting.
type noSeat struct{}

func (noSeat) Start(context.Context, jobs.Record) error { return nil }
