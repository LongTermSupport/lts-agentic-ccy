// Package seatusage gives each ccy seat a read-only file of its own token's usage windows (issue
// 182). The launch makes the seat's directory and mounts its view; a host timer writes the file.
// A seat never runs ccy and holds no credential for this, and the file carries no token name.
package seatusage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// MountDest is where a seat finds SnapshotName.
	MountDest = "/run/ccy/usage"
	// SnapshotName is the file in MountDest.
	SnapshotName = "usage.json"

	// viewDir is the part of a seat's host directory the seat sees; tokenFile sits beside it.
	viewDir   = "view"
	tokenFile = "token"

	// noTokenName is the ccy-token label of a session whose token was not chosen by name.
	noTokenName = "none"

	// UsageTTL is the reader's cache time for this writer: it fetches again often enough that
	// captured_at, when the figures were fetched, stays inside the 15 minutes a reader of the
	// file allows.
	UsageTTL = "CCY_USAGE_TTL=300"

	usageLimit  = 2 * time.Minute
	schema      = 1
	statusOK    = "ok"
	unavailable = "unavailable"

	reportFailed   = "report-failed"
	tokenNotListed = "token-not-listed"
	noToken        = "no-token-name"

	fullPercent = 100
	hundredths  = 100
)

var reasonCode = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func root(runtime string) string { return filepath.Join(runtime, "ccy", "usage") }

func seatDir(runtime, container string) (string, error) {
	if container == "" || container == "." || container == ".." || strings.ContainsRune(container, filepath.Separator) {
		return "", fmt.Errorf("the container name %q cannot name a directory", container)
	}

	return filepath.Join(root(runtime), container), nil
}

// Prepare makes the seat's directory under runtime (the user's XDG_RUNTIME_DIR), records which
// token it runs on, and returns the run arguments that show it its view read-only. relabel is the
// SELinux mount option, or empty.
func Prepare(runtime, container, token, relabel string) ([]string, error) {
	dir, err := seatDir(runtime, container)
	if err != nil {
		return nil, err
	}

	view := filepath.Join(dir, viewDir)
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(view, 0o700)); err != nil {
		return nil, fmt.Errorf("the usage directory %s: %w", dir, err)
	}

	if err := os.WriteFile(filepath.Join(dir, tokenFile), []byte(token+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("the usage directory %s: %w", dir, err)
	}

	opts := "ro"
	if relabel != "" {
		opts += "," + relabel
	}

	return []string{"-v", view + ":" + MountDest + ":" + opts}, nil
}

// Remove takes away a seat's directory, once its container has ended.
func Remove(runtime, container string) error {
	dir, err := seatDir(runtime, container)
	if err != nil {
		return err
	}

	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("the usage directory %s: %w", dir, err)
	}

	return nil
}

// Writer writes every seat's snapshot from one reading of `ccy --token-usage --json`.
type Writer struct {
	// Runtime is the user's XDG_RUNTIME_DIR.
	Runtime string
	// Report is `ccy --token-usage --json`: its document, and an error when it did not succeed.
	Report func(context.Context) ([]byte, error)
	Now    func() time.Time
}

type window struct {
	Window  string     `json:"window"`
	Percent *float64   `json:"percent"`
	Reset   *time.Time `json:"reset"`
}

// snapshot is the file's whole contract: a field added here reaches a seat.
type snapshot struct {
	CapturedAt time.Time `json:"captured_at"`
	Windows    [2]window `json:"windows"`
	Status     string    `json:"status,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

// row is what is taken from a token of the report; every other field stays in it.
type row struct {
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	ReasonCode string   `json:"reason_code"`
	FiveHour   *float64 `json:"five_hour_pct"`
	SevenDay   *float64 `json:"seven_day_pct"`
	// The times are decoded as times, so that nothing but a time can reach the file.
	Resets struct {
		FiveHour *time.Time `json:"five_hour"`
		SevenDay *time.Time `json:"seven_day"`
	} `json:"resets"`
	FetchedAt *time.Time `json:"fetched_at"`
}

// Run writes each seat's file. With no seat it reads nothing. A reading that fails is written to
// every seat as a gap with its reason, and returned.
func (w Writer) Run(ctx context.Context) error {
	seats, seatsErr := w.seats()
	if len(seats) == 0 {
		return seatsErr
	}

	rows, readErr := w.read(ctx)
	errs := []error{seatsErr, readErr}

	for container, token := range seats {
		shot, shotErr := w.snapshot(token, rows, readErr != nil)
		errs = append(errs, shotErr, w.write(container, shot))
	}

	return errors.Join(errs...)
}

// seats is every seat's container name with the token it runs on. An entry that cannot be read is
// in the error, and keeps no other seat from its file.
func (w Writer) seats() (map[string]string, error) {
	entries, err := os.ReadDir(root(w.Runtime))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("the usage directory: %w", err)
	}

	seats := map[string]string{}

	var errs []error

	for _, entry := range entries {
		token, err := os.ReadFile(filepath.Join(root(w.Runtime), entry.Name(), tokenFile))

		switch {
		case errors.Is(err, fs.ErrNotExist):
			// A launch between making the directory and naming its token, or a seat just removed.
		case err != nil:
			errs = append(errs, fmt.Errorf("the token name of %s: %w", entry.Name(), err))
		default:
			seats[entry.Name()] = strings.TrimSpace(string(token))
		}
	}

	return seats, errors.Join(errs...)
}

// read is the report's tokens by name. The reader exits non-zero when no token has figures and
// still prints why, so its output is judged and not its status.
func (w Writer) read(ctx context.Context) (map[string]row, error) {
	ctx, cancel := context.WithTimeout(ctx, usageLimit)
	defer cancel()

	text, runErr := w.Report(ctx)

	var doc struct {
		Schema int    `json:"schema"`
		Tokens *[]row `json:"tokens"`
	}
	if err := json.Unmarshal(text, &doc); err != nil || doc.Schema != schema || doc.Tokens == nil {
		return nil, errors.Join(fmt.Errorf("ccy --token-usage --json gave no report of schema %d", schema), runErr, err)
	}

	rows := make(map[string]row, len(*doc.Tokens))
	for _, r := range *doc.Tokens {
		// The reader lists a usable token before an expired one of the same name.
		if _, seen := rows[r.Name]; !seen || r.Status == statusOK {
			rows[r.Name] = r
		}
	}

	return rows, nil
}

func (w Writer) gap(reason string) snapshot {
	return snapshot{
		CapturedAt: *utc(new(w.Now())), Windows: [2]window{{Window: "5h"}, {Window: "7d"}},
		Status: unavailable, Reason: reason,
	}
}

// utc puts a time in the contract's form: UTC, whole seconds. No time stays no time.
func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}

	out := t.UTC().Truncate(time.Second)

	return &out
}

func (w Writer) snapshot(token string, rows map[string]row, readFailed bool) (snapshot, error) {
	r, listed := rows[token]

	switch {
	case token == noTokenName || token == "":
		return w.gap(noToken), nil
	case readFailed:
		return w.gap(reportFailed), nil
	case !listed:
		return w.gap(tokenNotListed), nil
	case r.Status != statusOK:
		if !reasonCode.MatchString(r.ReasonCode) {
			return w.gap(reportFailed), errors.New("the report gives an unavailable token no reason_code")
		}

		return w.gap(r.ReasonCode), nil
	}

	if r.FetchedAt == nil {
		return w.gap(reportFailed), errors.New("the report gives figures with no time of fetching")
	}

	return snapshot{CapturedAt: *utc(r.FetchedAt), Windows: [2]window{
		{Window: "5h", Percent: percent(r.FiveHour), Reset: utc(r.Resets.FiveHour)},
		{Window: "7d", Percent: percent(r.SevenDay), Reset: utc(r.Resets.SevenDay)},
	}}, nil
}

// percent keeps a figure inside the contract's 0 to 100, to two decimals.
func percent(figure *float64) *float64 {
	if figure == nil {
		return nil
	}

	out := math.Round(min(max(*figure, 0), fullPercent)*hundredths) / hundredths

	return &out
}

// write replaces a seat's file in one step, so a reader never sees half of one. A seat whose
// directory went while the report was read has ended, and is left alone.
func (w Writer) write(container string, shot snapshot) error {
	dir, err := seatDir(w.Runtime, container)
	if err != nil {
		return err
	}

	text, err := json.Marshal(shot)
	if err != nil {
		return fmt.Errorf("the snapshot of %s: %w", container, err)
	}

	// The temporary file is made outside the view, so the seat never sees it.
	temp := filepath.Join(dir, SnapshotName+".new")

	err = os.WriteFile(temp, append(text, '\n'), 0o600)
	if err == nil {
		err = os.Rename(temp, filepath.Join(dir, viewDir, SnapshotName))
	}

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("the snapshot of %s: %w", container, err)
	}

	return nil
}
