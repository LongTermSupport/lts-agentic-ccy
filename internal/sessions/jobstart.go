package sessions

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/jobs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdJobStart names the subcommand that starts a job seat (Plan 00029, point 3).
const cmdJobStart = "job-start"

// defaultJobLimit is how long a job may run when its starter names no limit.
const defaultJobLimit = 15 * time.Minute

// errNoSeatYet is what starts a job's seat until the profile-to-configuration step exists: a
// seat that could not be isolated is not started, so the job fails with its record kept.
var errNoSeatYet = errors.New("no job seat can be started yet: its isolated configuration (Plan 00029 Task 3.4) is not built")

// noSeatYet is the job Starter until Task 3.4.
type noSeatYet struct{}

func (noSeatYet) Start(context.Context, jobs.Record) error { return errNoSeatYet }

// jobStart starts a job seat for one job: `job-start --kind K --job-file F --inputs D [--limit
// DURATION]`, the limit being how long the job may run (15m when not given). The job's record is
// written before the seat starts, so a crash between the two leaves a record and no seat. The
// job's id is the one line on stdout, printed only once the seat has started; a seat that did not
// start leaves its record failed, says why on stderr and exits 1. A job record is kept apart
// from the session records, so no restore ever resumes it.
func (a *App) jobStart(ctx context.Context, args []string) term.ExitCode {
	q, problem := parseJobStart(args)
	if problem != "" {
		return a.usageError(problem)
	}
	dir, err := registry.Dir(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	run := &jobs.Runner{
		Store: jobs.NewStore(filepath.Join(filepath.Dir(dir), "jobs")), Starter: noSeatYet{},
		Now: a.Now, Rand: rand.Reader,
	}
	id, err := run.Start(ctx, q)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	a.out(id + "\n")
	return term.ExitOK
}

// parseJobStart reads the flags, each given once with a value, and says what is wrong.
func parseJobStart(args []string) (jobs.Request, string) {
	q := jobs.Request{Limit: defaultJobLimit}
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		flag := args[i]
		if i+1 >= len(args) {
			return jobs.Request{}, flag + " needs a value."
		}
		if seen[flag] {
			return jobs.Request{}, flag + " is given twice."
		}
		seen[flag] = true
		value := args[i+1]
		switch flag {
		case "--kind":
			q.Kind = value
		case "--job-file":
			q.JobFile = value
		case "--inputs":
			q.InputsDir = value
		case "--limit":
			d, err := time.ParseDuration(value)
			if err != nil {
				return jobs.Request{}, "--limit '" + value + "' is not a duration such as 15m."
			}
			q.Limit = d
		default:
			return jobs.Request{}, "unexpected argument '" + flag + "'."
		}
	}
	for _, need := range []string{"--kind", "--job-file", "--inputs"} {
		if !seen[need] {
			return jobs.Request{}, cmdJobStart + " needs " + need + "."
		}
	}
	return q, ""
}
