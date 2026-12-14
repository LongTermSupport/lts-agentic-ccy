package screenwatch

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// RouteConfig is the router's limits, all of them configuration keys.
type RouteConfig struct {
	// Ceiling is the most raises and reminders sent to one coordinator in CeilingWindow; the surplus
	// is folded into a digest.
	Ceiling       int
	CeilingWindow time.Duration
	// DigestEvery is the fewest time between two digests to one coordinator.
	DigestEvery time.Duration
	// FlipSeats is how many seats may raise inside FlipWindow before it reads as a fleet flip, a
	// classifier that no longer fits Claude Code, not seats that are each stuck.
	FlipSeats  int
	FlipWindow time.Duration
	// MismatchHold is how long after the first mismatch alert the per-seat raises are held;
	// MismatchRepeat is how often the alert repeats while the mismatch lasts.
	MismatchHold   time.Duration
	MismatchRepeat time.Duration
}

// MessageKind is what a message to a coordinator says.
type MessageKind string

// The kinds of message.
const (
	MsgRaise    MessageKind = "raise"
	MsgRemind   MessageKind = "remind"
	MsgClear    MessageKind = "clear"
	MsgDigest   MessageKind = "digest"
	MsgMismatch MessageKind = "mismatch"
)

// SeatLine is one seat and why it is raised: names only.
type SeatLine struct {
	Seat  string
	Cause Cause
}

// Message is one thing to send. To names the group a ceiling counts against, the seat's team;
// teamchat finds the coordinator from the roster. ReportsRoom is true when the stuck seat is its own
// coordinator or has none, which teamchat settles again.
type Message struct {
	Kind        MessageKind
	To          string
	ReportsRoom bool
	Seat        string
	// SeatID is the seat's full ID, the name teamchat knows it by.
	SeatID string
	Cause  Cause
	Since  time.Time
	// Unproven marks a raise sent while the classifier is known not to fit this Claude Code.
	Unproven bool
	// Ended marks a clear whose session is over rather than back on a normal screen.
	Ended bool
	// Version is the Claude Code version a mismatch names.
	Version string
	// Seats is every seat raised to the coordinator, for a digest.
	Seats []SeatLine
}

// Version is what the router knows of the installed Claude Code against the captured goldens.
type Version struct {
	// Mismatch is true when the installed version is newer than the newest golden.
	Mismatch  bool
	Installed string
}

type heldRaise struct {
	coordinator string
	event       Event
}

type flip struct {
	seat string
	at   time.Time
}

// Router turns the machine's events into the messages that go out: it bounds the volume per
// coordinator without hiding a seat, and holds the per-seat raises while the classifier is known
// not to fit.
type Router struct {
	cfg RouteConfig

	sent      map[string][]time.Time
	raised    map[string]map[string]Cause
	announced map[string]bool
	ids       map[string]string
	digestAt  map[string]time.Time
	pending   map[string]bool

	flips         []flip
	mismatchSince time.Time
	lastMismatch  time.Time
	mismatchTo    string
	held          map[string]heldRaise
}

// NewRouter is a router that has sent nothing.
func NewRouter(cfg RouteConfig) *Router {
	return &Router{
		cfg:       cfg,
		sent:      map[string][]time.Time{},
		raised:    map[string]map[string]Cause{},
		announced: map[string]bool{},
		ids:       map[string]string{},
		digestAt:  map[string]time.Time{},
		pending:   map[string]bool{},
		held:      map[string]heldRaise{},
	}
}

func (r *Router) address(coordinator, seat string) (string, bool) {
	if coordinator == "" || coordinator == seat {
		return "", true
	}
	return coordinator, false
}

func (r *Router) markRaised(coordinator, seat string, cause Cause) {
	if r.raised[coordinator] == nil {
		r.raised[coordinator] = map[string]Cause{}
	}
	r.raised[coordinator][seat] = cause
}

// Route takes one machine event for a seat whose coordinator is given ("" when it has none).
func (r *Router) Route(now time.Time, coordinator string, ev Event, v Version) []Message {
	switch ev.Kind {
	case Clear:
		return r.clear(coordinator, ev)
	case Remind:
		if !r.mismatchSince.IsZero() && now.Sub(r.mismatchSince) < r.cfg.MismatchHold {
			return nil
		}
		return r.send(now, coordinator, ev, MsgRemind)
	case Raise:
		return r.raise(now, coordinator, ev, v)
	}
	return nil
}

// Forget drops a seat whose session is gone, and says so to the coordinator it was raised to when
// it had been announced: its stuck notice must not stand forever, nor a digest name a dead seat.
func (r *Router) Forget(seat string) []Message {
	var out []Message
	for _, coordinator := range slices.Sorted(maps.Keys(r.raised)) {
		cause, raised := r.raised[coordinator][seat]
		if !raised {
			continue
		}
		delete(r.raised[coordinator], seat)
		if r.announced[seat] {
			to, room := r.address(coordinator, seat)
			out = append(out, Message{Kind: MsgClear, To: to, ReportsRoom: room, Seat: seat, SeatID: r.ids[seat], Cause: cause, Ended: true})
		}
	}
	delete(r.announced, seat)
	delete(r.held, seat)
	delete(r.ids, seat)
	return out
}

func (r *Router) clear(coordinator string, ev Event) []Message {
	delete(r.raised[coordinator], ev.Seat)
	delete(r.held, ev.Seat)
	if !r.announced[ev.Seat] {
		return nil
	}
	delete(r.announced, ev.Seat)
	delete(r.ids, ev.Seat)
	to, room := r.address(coordinator, ev.Seat)
	return []Message{{Kind: MsgClear, To: to, ReportsRoom: room, Seat: ev.Seat, SeatID: ev.ID, Cause: ev.Cause, Since: ev.Since, Ended: ev.Ended}}
}

func (r *Router) raise(now time.Time, coordinator string, ev Event, v Version) []Message {
	r.markRaised(coordinator, ev.Seat, ev.Cause)
	r.ids[ev.Seat] = ev.ID
	var out []Message
	// Only an unknown screen is evidence of a new Claude Code: seats on one account reach the same
	// usage limit together, and that notice is the one that must get through.
	if r.mismatchSince.IsZero() && (v.Mismatch || (ev.Cause == CauseAbnormal && r.flipped(now, ev.Seat))) {
		r.mismatchSince, r.lastMismatch = now, now
		r.mismatchTo = coordinator
		to, room := r.address(coordinator, "")
		out = append(out, Message{Kind: MsgMismatch, To: to, ReportsRoom: room, Version: v.Installed})
	}
	if !r.mismatchSince.IsZero() {
		if now.Sub(r.mismatchSince) < r.cfg.MismatchHold {
			r.held[ev.Seat] = heldRaise{coordinator, ev}
			return out
		}
		return append(out, r.sendUnproven(now, coordinator, ev, MsgRaise)...)
	}
	return append(out, r.send(now, coordinator, ev, MsgRaise)...)
}

// flipped records a raise and says whether more than FlipSeats distinct seats raised inside
// FlipWindow.
func (r *Router) flipped(now time.Time, seat string) bool {
	// A session on two teams is one session: its team suffix is not a second seat.
	if session, _, hasTeam := strings.Cut(seat, "@"); hasTeam {
		seat = session
	}
	r.flips = append(r.flips, flip{seat, now})
	r.flips = slices.DeleteFunc(r.flips, func(f flip) bool { return now.Sub(f.at) > r.cfg.FlipWindow })
	seats := map[string]bool{}
	for _, f := range r.flips {
		seats[f.seat] = true
	}
	return len(seats) > r.cfg.FlipSeats
}

func (r *Router) sendUnproven(now time.Time, coordinator string, ev Event, kind MessageKind) []Message {
	msgs := r.send(now, coordinator, ev, kind)
	for i := range msgs {
		if msgs[i].Kind == kind {
			msgs[i].Unproven = true
		}
	}
	return msgs
}

// send sends a raise or a reminder unless the coordinator's ceiling is reached, when it folds it
// into a digest instead (at once, or at the next Flush if one went out lately).
func (r *Router) send(now time.Time, coordinator string, ev Event, kind MessageKind) []Message {
	r.sent[coordinator] = slices.DeleteFunc(r.sent[coordinator], func(t time.Time) bool {
		return now.Sub(t) >= r.cfg.CeilingWindow
	})
	if len(r.sent[coordinator]) >= r.cfg.Ceiling {
		if last, ok := r.digestAt[coordinator]; !ok || now.Sub(last) >= r.cfg.DigestEvery {
			return []Message{r.digest(now, coordinator)}
		}
		r.pending[coordinator] = true
		return nil
	}
	r.sent[coordinator] = append(r.sent[coordinator], now)
	r.announced[ev.Seat] = true
	to, room := r.address(coordinator, ev.Seat)
	return []Message{{Kind: kind, To: to, ReportsRoom: room, Seat: ev.Seat, SeatID: ev.ID, Cause: ev.Cause, Since: ev.Since}}
}

func (r *Router) digest(now time.Time, coordinator string) Message {
	r.digestAt[coordinator] = now
	delete(r.pending, coordinator)
	var seats []SeatLine
	for seat, cause := range r.raised[coordinator] {
		// The digest names a seat by the handle teamchat checks against its roster.
		seats = append(seats, SeatLine{r.ids[seat], cause})
		// A seat the digest names has been told of, so its recovery is told too.
		r.announced[seat] = true
	}
	slices.SortFunc(seats, func(a, b SeatLine) int {
		switch {
		case a.Seat < b.Seat:
			return -1
		case a.Seat > b.Seat:
			return 1
		}
		return 0
	})
	to, room := r.address(coordinator, "")
	return Message{Kind: MsgDigest, To: to, ReportsRoom: room, Seats: seats}
}

// Flush sends what is due without a new event: digests held back by DigestEvery, the held raises
// once the mismatch hold ends, and the hourly mismatch alert while the mismatch lasts.
func (r *Router) Flush(now time.Time, v Version) []Message {
	var out []Message
	if !r.mismatchSince.IsZero() && now.Sub(r.mismatchSince) >= r.cfg.MismatchHold {
		out = append(out, r.release(now)...)
		if !v.Mismatch {
			r.mismatchSince, r.lastMismatch, r.flips = time.Time{}, time.Time{}, nil
		} else if now.Sub(r.lastMismatch) >= r.cfg.MismatchRepeat {
			r.lastMismatch = now
			to, room := r.address(r.mismatchTo, "")
			out = append(out, Message{Kind: MsgMismatch, To: to, ReportsRoom: room, Version: v.Installed})
		}
	}
	for _, coordinator := range slices.Sorted(maps.Keys(r.pending)) {
		if now.Sub(r.digestAt[coordinator]) >= r.cfg.DigestEvery {
			out = append(out, r.digest(now, coordinator))
		}
	}
	return out
}

// release sends the held raises, marked unproven, in seat order.
func (r *Router) release(now time.Time) []Message {
	var out []Message
	for _, seat := range slices.Sorted(maps.Keys(r.held)) {
		h := r.held[seat]
		delete(r.held, seat)
		out = append(out, r.sendUnproven(now, h.coordinator, h.event, MsgRaise)...)
	}
	return out
}
