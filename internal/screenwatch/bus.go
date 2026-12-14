package screenwatch

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// NoticeKind is what a notice says, the kinds teamchat's notice verb takes.
type NoticeKind string

// The kinds of notice. A notice of the first two names a seat; a digest and a mismatch name none and
// go to the reports room. Cleared is the end of a stuck or usage-limit notice.
const (
	NoticeStuck      NoticeKind = "stuck"
	NoticeUsageLimit NoticeKind = "usage-limit"
	NoticeMismatch   NoticeKind = "classifier-mismatch"
	NoticeDigest     NoticeKind = "digest"
	NoticeCleared    NoticeKind = "cleared"
	// NoticeDetectorDown says the detector itself is not running, so no seat is being watched.
	NoticeDetectorDown NoticeKind = "detector-down"
)

// Notice limits teamchat holds a notice to: at most this many key: value lines, in this many bytes.
const (
	maxNoticeLines = 8
	maxNoticeBytes = 1024
)

// Notice is a fact for teamchat to post about a seat: it is a fact from a host process, never a
// message as the seat. Seat is the full seat ID, "" for a digest or a mismatch; Team is the team
// the notice is about.
type Notice struct {
	Kind  NoticeKind
	Seat  string
	Team  string
	Lines []string
}

// Text is the notice's lines as the verb reads them on stdin.
func (n Notice) Text() string { return strings.Join(n.Lines, "\n") + "\n" }

// Bus is where notices go: teamchat's host-side notice verb in production and a fake in tests.
type Bus interface {
	Notify(ctx context.Context, n Notice) error
}

// Detail is what a notice carries about the seat's screen beyond the message itself. The Excerpt
// can only be built by screen.NewExcerpt, so no raw pane reaches a notice; Reset is the usage-limit
// screen's reset time as the screen shows it ("" when it does not show one).
type Detail struct {
	Excerpt screen.Excerpt
	Reset   string
}

// Format is a message as a notice: key: value lines, no markup, within the notice limits.
func Format(m Message, now time.Time, d Detail) Notice {
	n := Notice{Team: m.To, Seat: m.SeatID}
	switch m.Kind {
	case MsgRaise, MsgRemind:
		n.Kind = NoticeStuck
		if m.Cause == CauseUsageLimit {
			n.Kind = NoticeUsageLimit
		}
		n.Lines = raiseLines(m, now, d)
	case MsgClear:
		n.Kind = NoticeCleared
		now := "back on a normal screen"
		if m.Ended {
			now = "session ended"
		}
		n.Lines = []string{"now: " + now, "was: " + string(m.Cause), "since: " + m.Since.UTC().Format(time.RFC3339)}
	case MsgDigest:
		n.Kind, n.Seat = NoticeDigest, ""
		n.Lines = digestLines(m.Seats)
	case MsgMismatch:
		n.Kind, n.Seat = NoticeMismatch, ""
		n.Lines = []string{"claude-code: " + versionOrUnknown(m.Version), "per-seat notices: held", "action: capture a golden for this Claude Code version"}
	}
	return n
}

func versionOrUnknown(v string) string {
	if v == "" {
		return "unknown (several seats left the normal screens at once)"
	}
	return v
}

func raiseLines(m Message, now time.Time, d Detail) []string {
	lines := []string{"cause: " + string(m.Cause)}
	if m.Cause == CauseUsageLimit {
		lines = append(lines, "reset: "+resetTime(d.Reset, now))
	} else {
		lines = append(lines, "held: "+heldFor(m.Since, now))
	}
	lines = append(lines, "since: "+m.Since.UTC().Format(time.RFC3339))
	if m.Kind == MsgRemind {
		lines = append(lines, "reminder: yes")
	}
	if ex := d.Excerpt.String(); ex != "" {
		lines = append(lines, "screen: "+ex)
	}
	if m.Unproven {
		lines = append(lines, "classifier: unproven for this Claude Code")
	}
	return lines
}

// digestLines are the count and as many seats as fit the notice limits, then how many were left
// out: a digest never grows past what teamchat accepts, and never hides that it is cut short.
func digestLines(seats []SeatLine) []string {
	lines := []string{fmt.Sprintf("seats: %d", len(seats))}
	listed := 0
	for _, s := range seats {
		next := append(slicesClone(lines), s.Seat+": "+string(s.Cause))
		if len(next)+1 > maxNoticeLines || len(strings.Join(next, "\n"))+len("\nmore: 999\n") > maxNoticeBytes {
			break
		}
		lines = next
		listed++
	}
	if listed < len(seats) {
		lines = append(lines, fmt.Sprintf("more: %d", len(seats)-listed))
	}
	return lines
}

func slicesClone(in []string) []string { return append([]string(nil), in...) }

var resetClock = regexp.MustCompile(`(?i)^(\d{1,2})(?::(\d{2}))?\s*(am|pm)\s*\(UTC\)$`)

// resetTime is the reset as an RFC 3339 UTC time when the screen gave a time of day in UTC, the
// next one at or after now; anything else is "unknown", never a guess.
func resetTime(shown string, now time.Time) string {
	m := resetClock.FindStringSubmatch(strings.TrimSpace(shown))
	if m == nil {
		return "unknown"
	}
	hour, err := strconv.Atoi(m[1])
	if err != nil || hour < 1 || hour > 12 {
		return "unknown"
	}
	minute := 0
	if m[2] != "" {
		if minute, err = strconv.Atoi(m[2]); err != nil || minute > 59 {
			return "unknown"
		}
	}
	hour %= 12
	if strings.EqualFold(m[3], "pm") {
		hour += 12
	}
	at := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), hour, minute, 0, 0, time.UTC)
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at.Format(time.RFC3339)
}

// heldFor is how long, in whole minutes, a seat has been off the normal screen.
func heldFor(since, now time.Time) string {
	mins := max(int(now.Sub(since)/time.Minute), 1)
	if mins >= 60 {
		return fmt.Sprintf("%dh%02dm", mins/60, mins%60)
	}
	return fmt.Sprintf("%dm", mins)
}

// Deliver formats a message and hands it to the bus. A send that fails is an error for the caller,
// never a skip.
func Deliver(ctx context.Context, bus Bus, m Message, now time.Time, d Detail) error {
	n := Format(m, now, d)
	if len(n.Lines) > maxNoticeLines || len(n.Text()) > maxNoticeBytes {
		return fmt.Errorf("the %s notice for %q is over the notice limits (%d lines, %d bytes)", m.Kind, m.Seat, len(n.Lines), len(n.Text()))
	}
	if err := bus.Notify(ctx, n); err != nil {
		return fmt.Errorf("the %s notice for %q was not delivered: %w", m.Kind, m.Seat, err)
	}
	return nil
}
