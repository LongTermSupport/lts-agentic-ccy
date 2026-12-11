package teams

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// failingWriter is an output that cannot be written to.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe is closed") }

// verbWith is the verb over checkout with the outputs given.
func verbWith(checkout string, stdout, stderr io.Writer) *SeatResume {
	return &SeatResume{
		Stdout: stdout, Stderr: stderr, Getenv: noHome,
		Getwd: func() (string, error) { return checkout, nil },
		NowMS: func() int64 { return 1793000000000 },
		NewID: func() (string, error) { return freshConvID, nil },
	}
}

// The verb never swallows a failure to say something: each is a failure of its own, exit 1, never
// the exit of a request refused.
func TestSeatResumeFailsWhenItsOutputCannotBeWritten(t *testing.T) {
	for name, tc := range map[string]struct {
		args      []string
		stdoutBad bool
	}{
		"the arguments it prints":                  {[]string{"--fresh", "1@team-a", "--"}, true},
		"the word for a fresh launch":              {[]string{"--fresh", "1@team-a", "--"}, false},
		"the word for a resumed one":               {[]string{"1@team-a", "--"}, false},
		"the word for seats chosen and never used": {[]string{"--given=other", "2@team-a", "--"}, false},
		"a refusal": {[]string{"1@team-a"}, false},
	} {
		// Each case has its own checkout: --fresh rewrites the seat's record.
		checkout := t.TempDir()
		plantTranscript(t, checkout, seatConvID)
		plantSeatRecord(t, checkout, "1@team-a", seatConvID)
		var stdout, stderr io.Writer = &bytes.Buffer{}, &bytes.Buffer{}
		if tc.stdoutBad {
			stdout = failingWriter{}
		} else {
			stderr = failingWriter{}
		}
		if code := verbWith(checkout, stdout, stderr).Run(tc.args); code != term.ExitFailure {
			t.Errorf("%s: exit %d, want %d", name, code, term.ExitFailure)
		}
	}
}

// A seat record that cannot be read is a failure of its own (exit 1), not a refusal of the request
// (exit 64): for a plain launch, a named conversation and the bare picker alike.
func TestSeatResumeFailsOnASeatRecordItCannotRead(t *testing.T) {
	for name, args := range map[string][]string{
		"a plain launch":       {"1@team-a", "--"},
		"a named conversation": {"1@team-a", "--", "--resume", seatConvID},
		"the bare picker":      {"1@team-a", "--", "--resume"},
	} {
		checkout := t.TempDir()
		record := conversation.SeatRecordPath(checkout, membership.Seat{Seat: "1", Team: "team-a"})
		if err := os.MkdirAll(filepath.Dir(record), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(record, []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		if code := verbWith(checkout, &out, &errOut).Run(args); code != term.ExitFailure || out.Len() != 0 || errOut.Len() == 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out.String(), errOut.String())
		}
	}
}

func TestSeatResumeFailsWhenTheWorkingDirectoryCannotBeRead(t *testing.T) {
	var out, errOut bytes.Buffer
	r := verbWith(t.TempDir(), &out, &errOut)
	r.Getwd = func() (string, error) { return "", errors.New("the directory is gone") }
	if code := r.Run([]string{"1@team-a", "--"}); code != term.ExitFailure || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "the working directory") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

// --fresh with a checkout whose seat records cannot be written is a failure, and it prints nothing.
func TestSeatResumeFreshFailsWhenTheRecordCannotBeWritten(t *testing.T) {
	notADirectory := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := verbWith(notADirectory, &out, &errOut).Run([]string{"--fresh", "1@team-a", "--"}); code != term.ExitFailure ||
		out.Len() != 0 || errOut.Len() == 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

// --rebind written among claude's own arguments, not ccy's, is the same as given to the verb.
func TestSeatResumeTakesARebindFromClaudesArguments(t *testing.T) {
	checkout := t.TempDir()
	plantTranscript(t, checkout, seatConvID)
	plantSeatRecord(t, checkout, "1@team-a", seatConvID)
	plantTranscript(t, checkout, otherConvID)
	if got := run(t, checkout, term.ExitOK, "1@team-a", "--", "--rebind", "--resume", otherConvID); got.out != "" {
		t.Fatalf("a named conversation adds nothing: stdout %q: %s", got.out, got.err)
	}
	if recordedID(t, checkout, "1@team-a") != otherConvID {
		t.Fatalf("the seats are not on %s", otherConvID)
	}
}
