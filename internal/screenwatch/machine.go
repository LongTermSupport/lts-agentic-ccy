// Package screenwatch decides, from samples of a session's screen, when a seat has been on a
// screen that is not a normal one for long enough to tell its coordinator (#188). The machine is
// pure: samples in, events out, with no clock, tmux or bus of its own.
package screenwatch

import (
	"maps"
	"slices"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// Config is the machine's timings, all of them configuration keys.
type Config struct {
	// Interval is the sample interval; the raise latency is Hold plus one Interval.
	Interval time.Duration
	// Hold is how long an abnormal or usage-limit screen is held before it is raised.
	Hold time.Duration
	// PromptHold is the longer hold of a launcher prompt, which waits for a person legitimately.
	PromptHold time.Duration
	// StalledHold is how long a Busy screen whose spinner or timer line has not advanced is held.
	StalledHold time.Duration
	// TypedHold is how long a typed line in the input box may stay unchanged and unsent before the
	// seat is raised as stalled; zero or less leaves a typed box unwatched (#189).
	TypedHold time.Duration
	// ClearAfter is how many consecutive normal samples clear a raised episode.
	ClearAfter int
	// ReminderFirst is when the first reminder follows the raise; ReminderEvery the later ones.
	ReminderFirst time.Duration
	ReminderEvery time.Duration
	// MaxReminders bounds the reminders of one episode.
	MaxReminders int
	// Grace is how long after a session starts that its screen is not raised.
	Grace time.Duration
	// MaxMisses is how many consecutive unreadable samples raise the seat as unreadable.
	MaxMisses int
	// ClientActive is how recent an attached client's activity must be for a person to count as
	// at the seat.
	ClientActive time.Duration
}

// minSamples is the fewest consecutive abnormal samples that raise, whatever Hold is.
const minSamples = 3

// Cause is why a seat is raised.
type Cause string

// The causes of a raise.
const (
	CauseAbnormal   Cause = "abnormal"
	CauseUsageLimit Cause = "usage-limit"
	CausePrompt     Cause = "launcher-prompt"
	CauseStalled    Cause = "stalled"
	CauseUnreadable Cause = "unreadable"
)

// EventKind is what the machine tells its caller to do.
type EventKind string

// The kinds of event.
const (
	Raise  EventKind = "raise"
	Remind EventKind = "remind"
	Clear  EventKind = "clear"
)

// Event is one thing for the caller to send: a raise, a reminder or a clear for a seat.
type Event struct {
	Kind EventKind
	Seat string
	// ID is the seat's full ID, which the caller sets from the registry; the machine knows sessions by name.
	ID    string
	Cause Cause
	// Since is when the screen was first seen not normal, in this episode.
	Since time.Time
	// Ended is set on a clear when the session is over, not back on a normal screen.
	Ended bool
}

// Sample is one reading of a seat's pane.
type Sample struct {
	Seat string
	At   time.Time
	// Readable is false when the pane could not be read at all.
	Readable bool
	Class    screen.Class
	// Busy and BusyLine describe a drawn box with a turn running: the spinner or timer line, whose
	// change from sample to sample is the sign the turn advances.
	Busy     bool
	BusyLine string
	// Typed and TypedKey describe a drawn box that holds an unsent line: TypedKey is a hash of the
	// line, never the line, whose sameness from sample to sample is the sign nobody is typing.
	Typed    bool
	TypedKey string
	// ClientActiveAt is the last activity of a tmux client attached to the seat's session; the zero
	// time means no client is attached.
	ClientActiveAt time.Time
	// StartedAt is when the session started, from its registry record.
	StartedAt time.Time
	// Urgent is set when a message to the seat has just failed to be delivered: a screen that is
	// not a normal one is then raised on this sample, without the hold, since the failure is the
	// evidence the hold waits for.
	Urgent bool
}

type episode struct {
	pendingCause Cause
	pendingSince time.Time
	pendingCount int

	raised     bool
	cause      Cause
	since      time.Time
	reminders  int
	nextRemind time.Time
	normals    int

	misses    int
	busySeen  bool
	busyLine  string
	busySince time.Time

	typedSeen  bool
	typedKey   string
	typedSince time.Time
}

// Machine holds every seat's episode.
type Machine struct {
	cfg   Config
	seats map[string]*episode
}

// NewMachine is a machine with no seat seen yet.
func NewMachine(cfg Config) *Machine {
	return &Machine{cfg: cfg, seats: map[string]*episode{}}
}

// Seats is the names of the seats the machine holds an episode for, in order.
func (m *Machine) Seats() []string { return slices.Sorted(maps.Keys(m.seats)) }

// Forget drops a seat's episode: its session is gone, so nothing of it carries over if the name
// comes back.
func (m *Machine) Forget(seat string) { delete(m.seats, seat) }

// bad is a sample that counts against a seat: why, since when, and whether it raises on this
// sample without waiting for a hold (its own window has already run).
type bad struct {
	cause     Cause
	since     time.Time
	hold      time.Duration
	immediate bool
}

// Observe takes one sample and returns the events it causes: at most one.
func (m *Machine) Observe(s Sample) []Event {
	ep := m.seats[s.Seat]
	if ep == nil {
		ep = &episode{}
		m.seats[s.Seat] = ep
	}
	b, isBad := m.judge(ep, s)
	if !isBad {
		return m.good(ep, s)
	}
	if s.Urgent && !b.immediate && b.cause != CauseUnreadable {
		b.immediate, b.since = true, s.At
	}
	if m.suppressed(s) {
		ep.pendingCause, ep.pendingCount = "", 0
		return nil
	}
	ep.normals = 0
	if ep.raised {
		return m.remind(ep, s)
	}
	return m.pend(ep, s, b)
}

// judge says whether a sample counts against the seat, and tracks the readings that need the
// samples before it: the miss count and the spinner line.
func (m *Machine) judge(ep *episode, s Sample) (bad, bool) {
	if !s.Readable {
		ep.misses++
		return bad{cause: CauseUnreadable, since: s.At, immediate: ep.misses >= m.cfg.MaxMisses}, true
	}
	ep.misses = 0
	switch s.Class {
	case screen.Normal:
		return m.judgeDrawn(ep, s)
	case screen.Ended:
		ep.busySeen, ep.busyLine = false, ""
		ep.typedSeen, ep.typedKey = false, ""
		return bad{}, false
	case screen.LauncherPrompt:
		return bad{cause: CausePrompt, hold: m.cfg.PromptHold}, true
	case screen.UsageLimit:
		return bad{cause: CauseUsageLimit, hold: m.cfg.Hold}, true
	case screen.Abnormal:
		return bad{cause: CauseAbnormal, hold: m.cfg.Hold}, true
	}
	// A class this machine does not know is as abnormal as an unknown screen.
	return bad{cause: CauseAbnormal, hold: m.cfg.Hold}, true
}

// judgeDrawn reads a drawn input box: an idle one is fine however long it lasts; a typed one is
// fine while its line changes; a turn running is fine while its line advances.
func (m *Machine) judgeDrawn(ep *episode, s Sample) (bad, bool) {
	if !s.Busy {
		ep.busySeen, ep.busyLine = false, ""
		return m.judgeTyped(ep, s)
	}
	ep.typedSeen, ep.typedKey = false, ""
	// busySeen, not an empty line, says a turn has been watched: a pane whose progress text is
	// empty is still a turn that has just begun.
	if !ep.busySeen || s.BusyLine != ep.busyLine {
		ep.busySeen, ep.busyLine, ep.busySince = true, s.BusyLine, s.At
		return bad{}, false
	}
	if s.At.Sub(ep.busySince) >= m.cfg.StalledHold {
		return bad{cause: CauseStalled, since: ep.busySince, immediate: true}, true
	}
	return bad{}, false
}

// judgeTyped reads a box that is not busy: a typed line unchanged for TypedHold is a stalled seat,
// not a different screen, so it is its own cause rather than a class. The first sample of a line,
// and any change to it, start the hold again.
func (m *Machine) judgeTyped(ep *episode, s Sample) (bad, bool) {
	if !s.Typed || m.cfg.TypedHold <= 0 {
		ep.typedSeen, ep.typedKey = false, ""
		return bad{}, false
	}
	if !ep.typedSeen || s.TypedKey != ep.typedKey {
		ep.typedSeen, ep.typedKey, ep.typedSince = true, s.TypedKey, s.At
		return bad{}, false
	}
	if s.At.Sub(ep.typedSince) >= m.cfg.TypedHold {
		return bad{cause: CauseStalled, since: ep.typedSince, immediate: true}, true
	}
	return bad{}, false
}

// suppressed is a bad sample that is not held against the seat: its session is still starting, or
// a person is at it (a client attached to its session was active recently).
func (m *Machine) suppressed(s Sample) bool {
	if !s.StartedAt.IsZero() && s.At.Sub(s.StartedAt) < m.cfg.Grace {
		return true
	}
	return !s.ClientActiveAt.IsZero() && s.At.Sub(s.ClientActiveAt) <= m.cfg.ClientActive
}

// good takes a sample that is not against the seat: it restarts a hold that has not run out, and
// counts toward clearing one that has.
func (m *Machine) good(ep *episode, s Sample) []Event {
	if !ep.raised {
		ep.pendingCause, ep.pendingCount = "", 0
		return nil
	}
	ep.normals++
	if ep.normals < m.cfg.ClearAfter {
		return nil
	}
	ev := Event{Kind: Clear, Seat: s.Seat, Cause: ep.cause, Since: ep.since, Ended: s.Class == screen.Ended}
	*ep = episode{
		busySeen: ep.busySeen, busyLine: ep.busyLine, busySince: ep.busySince,
		typedSeen: ep.typedSeen, typedKey: ep.typedKey, typedSince: ep.typedSince,
	}
	return []Event{ev}
}

func (m *Machine) remind(ep *episode, s Sample) []Event {
	if ep.reminders >= m.cfg.MaxReminders || s.At.Before(ep.nextRemind) {
		return nil
	}
	ep.reminders++
	ep.nextRemind = ep.nextRemind.Add(m.cfg.ReminderEvery)
	return []Event{{Kind: Remind, Seat: s.Seat, Cause: ep.cause, Since: ep.since}}
}

func (m *Machine) pend(ep *episode, s Sample, b bad) []Event {
	if !b.immediate {
		if ep.pendingCause != b.cause || ep.pendingCount == 0 {
			ep.pendingCause, ep.pendingSince, ep.pendingCount = b.cause, s.At, 0
		}
		ep.pendingCount++
		if b.hold == 0 || ep.pendingCount < minSamples || s.At.Sub(ep.pendingSince) < b.hold {
			return nil
		}
		b.since = ep.pendingSince
	} else if b.cause == CauseUnreadable {
		b.since = s.At
	}
	ep.raised, ep.cause, ep.since = true, b.cause, b.since
	ep.reminders, ep.nextRemind = 0, s.At.Add(m.cfg.ReminderFirst)
	ep.pendingCause, ep.pendingCount = "", 0
	return []Event{{Kind: Raise, Seat: s.Seat, Cause: b.cause, Since: b.since}}
}
