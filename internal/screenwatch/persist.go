package screenwatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// EpisodeState is one seat's episode as kept between runs.
type EpisodeState struct {
	PendingCause Cause
	PendingSince time.Time
	PendingCount int
	Raised       bool
	Cause        Cause
	Since        time.Time
	Reminders    int
	NextRemind   time.Time
	Normals      int
	Misses       int
	BusySeen     bool
	BusyLine     string
	BusySince    time.Time
	TypedSeen    bool
	TypedKey     string
	TypedSince   time.Time
}

// HeldState is a raise held back by a classifier mismatch.
type HeldState struct {
	Coordinator string
	Event       Event
}

// FlipState is one seat's raise inside the fleet-flip window.
type FlipState struct {
	Seat string
	At   time.Time
}

// RouterState is the router's counters and sets as kept between runs: without them a restart
// resets every ceiling and forgets which seats a coordinator was told of.
type RouterState struct {
	Sent          map[string][]time.Time
	Raised        map[string]map[string]Cause
	Announced     map[string]bool
	IDs           map[string]string
	DigestAt      map[string]time.Time
	Pending       map[string]bool
	Flips         []FlipState
	MismatchSince time.Time
	LastMismatch  time.Time
	MismatchTo    string
	Held          map[string]HeldState
}

// ErrStateUnusable is a state file that was read and cannot be used: not JSON, or of another
// layout. Trying again will not change it, which tells it from a read that failed.
var ErrStateUnusable = errors.New("the state file is not one this version can use")

// stateVersion is the one layout of State this reads; any other is refused, so a changed layout
// never loads as zero values that forget every open episode.
const stateVersion = 1

// State is everything the detector keeps between runs, so a restart re-raises nothing.
type State struct {
	V        int
	Episodes map[string]EpisodeState
	Router   RouterState
}

// StateStore keeps the State. Load says found false on a first run; a state that cannot be read
// is an error, never a first run, since a first run raises every open episode again.
type StateStore interface {
	Load() (State, bool, error)
	Save(State) error
}

// Snapshot is the machine's episodes.
func (m *Machine) Snapshot() map[string]EpisodeState {
	out := make(map[string]EpisodeState, len(m.seats))
	for seat, ep := range m.seats {
		out[seat] = EpisodeState{
			PendingCause: ep.pendingCause, PendingSince: ep.pendingSince, PendingCount: ep.pendingCount,
			Raised: ep.raised, Cause: ep.cause, Since: ep.since, Reminders: ep.reminders,
			NextRemind: ep.nextRemind, Normals: ep.normals, Misses: ep.misses,
			BusySeen: ep.busySeen, BusyLine: ep.busyLine, BusySince: ep.busySince,
			TypedSeen: ep.typedSeen, TypedKey: ep.typedKey, TypedSince: ep.typedSince,
		}
	}
	return out
}

// Restore replaces the machine's episodes with a snapshot.
func (m *Machine) Restore(episodes map[string]EpisodeState) {
	m.seats = make(map[string]*episode, len(episodes))
	for seat, e := range episodes {
		m.seats[seat] = &episode{
			pendingCause: e.PendingCause, pendingSince: e.PendingSince, pendingCount: e.PendingCount,
			raised: e.Raised, cause: e.Cause, since: e.Since, reminders: e.Reminders,
			nextRemind: e.NextRemind, normals: e.Normals, misses: e.Misses,
			busySeen: e.BusySeen, busyLine: e.BusyLine, busySince: e.BusySince,
			typedSeen: e.TypedSeen, typedKey: e.TypedKey, typedSince: e.TypedSince,
		}
	}
}

// Snapshot is the router's counters and sets.
func (r *Router) Snapshot() RouterState {
	s := RouterState{
		Sent: r.sent, Raised: r.raised, Announced: r.announced, IDs: r.ids,
		DigestAt: r.digestAt, Pending: r.pending, MismatchSince: r.mismatchSince,
		LastMismatch: r.lastMismatch, MismatchTo: r.mismatchTo, Held: map[string]HeldState{},
	}
	for _, f := range r.flips {
		s.Flips = append(s.Flips, FlipState{f.seat, f.at})
	}
	for seat, h := range r.held {
		s.Held[seat] = HeldState{h.coordinator, h.event}
	}
	return s
}

// Restore replaces the router's counters and sets with a snapshot.
func (r *Router) Restore(s RouterState) {
	r.sent, r.raised, r.announced, r.ids = orEmpty(s.Sent), orEmpty(s.Raised), orEmpty(s.Announced), orEmpty(s.IDs)
	r.digestAt, r.pending = orEmpty(s.DigestAt), orEmpty(s.Pending)
	r.mismatchSince, r.lastMismatch, r.mismatchTo = s.MismatchSince, s.LastMismatch, s.MismatchTo
	r.flips = nil
	for _, f := range s.Flips {
		r.flips = append(r.flips, flip{f.Seat, f.At})
	}
	r.held = map[string]heldRaise{}
	for seat, h := range s.Held {
		r.held[seat] = heldRaise{h.Coordinator, h.Event}
	}
}

func orEmpty[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return map[K]V{}
	}
	return m
}

// FileState keeps the State in a file, written by a rename so a reader never sees half of it.
type FileState struct {
	Path string
}

// Load reads the state; found is false when there is no file yet.
func (f FileState) Load() (State, bool, error) {
	raw, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("the detector's state %s could not be read: %w", f.Path, err)
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return State{}, false, fmt.Errorf("the detector's state %s is not readable, and starting fresh would raise every open episode again: %w", f.Path, errors.Join(ErrStateUnusable, err))
	}
	if s.V != stateVersion {
		return State{}, false, fmt.Errorf("the detector's state %s is version %d, this reads version %d only; delete it to start fresh, which raises every open episode again: %w", f.Path, s.V, stateVersion, ErrStateUnusable)
	}
	return s, true, nil
}

// Save writes the state.
func (f FileState) Save(s State) error {
	s.V = stateVersion
	raw, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("the detector's state could not be encoded: %w", err)
	}
	dir := filepath.Dir(f.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("the state directory %s could not be made: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(f.Path)+".tmp")
	if err != nil {
		return fmt.Errorf("the detector's state could not be written: %w", err)
	}
	_, werr := tmp.Write(raw)
	// The bytes reach the disk before the rename, so a power loss cannot leave an empty state.
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := firstError(werr, serr, cerr); err != nil {
		return fmt.Errorf("the detector's state could not be written: %w", err)
	}
	if err := os.Rename(tmp.Name(), f.Path); err != nil {
		return fmt.Errorf("the detector's state could not be put in place: %w", err)
	}
	return nil
}
