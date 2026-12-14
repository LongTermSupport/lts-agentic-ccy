package screenwatch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// failureVersion is the one version of the teamchat failures record this reads; any other is
// refused loudly rather than half understood.
const failureVersion = 1

// overlap is how far each read reaches back before the newest record seen: at_ms is when the
// failure was written, not when it happened, so one can land behind a record already read.
const overlap = 60 * time.Second

// exitPartial is the verb's exit for an answer that is partial: records were printed, some team
// or member could not be read.
const exitPartial = 3

// failureRecord is one line of `teamchat failures`: a delivery to a seat that did not happen.
type failureRecord struct {
	V      int    `json:"v"`
	Team   string `json:"team"`
	Seat   string `json:"seat"`
	Reason string `json:"reason"`
	AtMs   int64  `json:"at_ms"`
	Item   string `json:"item"`
}

// SeatFailure is a failed delivery to a seat that maps to a ccy session: the screen of that
// session is to be read at once.
type SeatFailure struct {
	Session string
	Seat    string
	Reason  string
	Item    string
}

// Polled is what one read of the verb found.
type Polled struct {
	// Failures are the failures not seen before, for seats that map to a session.
	Failures []SeatFailure
	// Unmapped are seats with a failure that map to no session: never guessed at.
	Unmapped []string
	// Partial is true when the verb said its answer was partial.
	Partial bool
	// Rejected counts the records and lines not used: not JSON, of another team, with no seat or
	// item, or from the future. They are counted so a bad feed is loud, never silent.
	Rejected int
}

// FailureWatch reads teamchat's failed-delivery record, once per sample cycle.
type FailureWatch struct {
	runner    execx.Runner
	team      string
	sessionOf func(seat string) (string, bool)
	timeout   time.Duration

	newestMs int64
	seen     map[string]int64
}

// NewFailureWatch is a watch that has read nothing. sessionOf maps a full seat ID to its ccy
// session, false for a seat it cannot place (a guest whose store is not on the host).
func NewFailureWatch(runner execx.Runner, team string, sessionOf func(string) (string, bool), timeout time.Duration) *FailureWatch {
	return &FailureWatch{runner: runner, team: team, sessionOf: sessionOf, timeout: timeout, seen: map[string]int64{}}
}

// Poll runs the verb once. A verb that hangs or fails is an error and leaves the watch where it
// was, so the cycle is missed and the next one reads the same span again.
func (w *FailureWatch) Poll(ctx context.Context, now time.Time) (Polled, error) {
	since := int64(0)
	if w.newestMs > 0 {
		since = max(w.newestMs-overlap.Milliseconds(), 0)
	}
	ctx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	res, err := w.runner.Run(ctx, execx.Cmd{Name: "teamchat", Args: []string{
		"failures", "--team", w.team, "--all-members", "--since", strconv.FormatInt(since, 10),
	}})
	var polled Polled
	if exit, isExit := errors.AsType[*execx.ExitError](err); isExit && exit.Code == exitPartial {
		polled.Partial = true
	} else if err != nil {
		return Polled{}, fmt.Errorf("the failed-delivery record of team %s could not be read: %w", w.team, err)
	}
	records, err := parseFailures(res.Stdout)
	if err != nil {
		return Polled{}, err
	}
	for _, r := range records {
		if !w.plausible(r, now) {
			polled.Rejected++
			continue
		}
		w.newestMs = max(w.newestMs, r.AtMs)
		key := r.Item + "|" + r.Seat
		if _, dup := w.seen[key]; dup {
			continue
		}
		w.seen[key] = r.AtMs
		session, ok := w.sessionOf(r.Seat)
		if !ok {
			polled.Unmapped = append(polled.Unmapped, r.Seat)
			continue
		}
		polled.Failures = append(polled.Failures, SeatFailure{Session: session, Seat: r.Seat, Reason: r.Reason, Item: r.Item})
	}
	w.forget(since)
	return polled, nil
}

// unreadable marks a line that was not JSON, so plausible refuses it and it is counted.
const unreadable = "\x00unreadable"

// maxFuture is how far past now a record's time may be: a seat's directory is writable from a
// container, so a forged time must not move the cursor out of reach of every later record.
const maxFuture = time.Minute

// plausible is whether a record is one this watch may act on: of its team, naming a seat and an
// item, and not from the future. A record that is not is counted by the caller, never used.
func (w *FailureWatch) plausible(r failureRecord, now time.Time) bool {
	return r.Item != unreadable && r.Team == w.team && r.Seat != "" && r.Item != "" &&
		r.AtMs <= now.Add(maxFuture).UnixMilli()
}

// forget drops the dedupe entries older than the span the next read starts from: nothing older is
// asked for again.
func (w *FailureWatch) forget(since int64) {
	for key, at := range w.seen {
		if at < since {
			delete(w.seen, key)
		}
	}
}

// parseFailures reads the verb's JSON lines, refusing a record of a version it does not know.
func parseFailures(out []byte) ([]failureRecord, error) {
	var records []failureRecord
	scan := bufio.NewScanner(bytes.NewReader(out))
	scan.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scan.Scan() {
		line := bytes.TrimSpace(scan.Bytes())
		if len(line) == 0 {
			continue
		}
		var r failureRecord
		if err := json.Unmarshal(line, &r); err != nil {
			records = append(records, failureRecord{V: failureVersion, Item: unreadable})
			continue
		}
		if r.V != failureVersion {
			// One record of another version must not blind the feed: it is counted, and the rest read.
			records = append(records, failureRecord{V: failureVersion, Item: unreadable})
			continue
		}
		records = append(records, r)
	}
	if err := scan.Err(); err != nil {
		return nil, fmt.Errorf("the failed-delivery records could not be read: %w", err)
	}
	return records, nil
}
