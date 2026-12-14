package screenwatch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	// maxDigestSeats and maxDigestBytes bound a digest: a count line and up to this many seat
	// handles, which teamchat checks against the roster.
	maxDigestSeats = 40
	maxDigestBytes = 4096
)

// Notice is a fact for teamchat to post about a seat: it is a fact from a host process, never a
// message as the seat. Seat is the full seat ID, "" for a digest or a mismatch; Team is the team
// the notice is about. Id names the episode a notice belongs to, so a retry of it is not a second
// notice; it is "" for a kind that has no episode.
type Notice struct {
	Kind  NoticeKind
	Seat  string
	Team  string
	ID    string
	Lines []string
}

// Text is the notice's lines as the verb reads them on stdin.
func (n Notice) Text() string { return strings.Join(n.Lines, "\n") + "\n" }

// Bus is where notices go: teamchat's host-side notice verb in production and a fake in tests.
type Bus interface {
	Notify(ctx context.Context, n Notice) error
}

// Detail is what a notice carries about the seat's screen beyond the message itself: the
// usage-limit screen's reset time as the screen shows it, in the shape screen.LimitReset allows
// ("" when it does not show one). No other text of a screen leaves the machine.
type Detail struct {
	Reset string
}

// classOf is the screen class a seat is on while it counts as stuck for cause.
func classOf(c Cause) screen.Class {
	switch c {
	case CauseUnreadable:
		return "unreadable"
	case CausePrompt:
		return screen.LauncherPrompt
	case CauseUsageLimit:
		return screen.UsageLimit
	case CauseStalled:
		return screen.Normal
	case CauseAbnormal:
		return screen.Abnormal
	}
	return screen.Abnormal
}

// Format is a message as a notice: the key: value lines of the grammar teamchat's notice verb
// holds each kind to, and nothing else.
func Format(m Message, now time.Time, d Detail) Notice {
	n := Notice{Team: m.To, Seat: m.SeatID}
	switch m.Kind {
	case MsgRaise, MsgRemind:
		n.Kind = NoticeStuck
		n.Lines = []string{"cause: " + causeWord(m.Cause), "class: " + string(classOf(m.Cause)), "since: " + sinceText(m.Since, now)}
		if m.Cause == CauseUsageLimit {
			n.Kind = NoticeUsageLimit
			n.Lines = []string{"class: " + string(screen.UsageLimit), "since: " + sinceText(m.Since, now)}
			// Checked again here, as the last step before the verb, so no caller can send pane text.
			if screen.IsResetTime(d.Reset) {
				n.Lines = append(n.Lines, "reset: "+d.Reset)
			}
		}
		n.ID = episodeID(n.Kind, m)
	case MsgClear:
		n.Kind = NoticeCleared
		back := string(screen.Normal)
		if m.Ended {
			back = string(screen.Ended)
		}
		n.Lines = []string{"cause: " + causeWord(m.Cause), "now: " + back, "was: " + string(classOf(m.Cause)), "since: " + sinceText(m.Since, now)}
	case MsgDigest:
		n.Kind, n.Seat = NoticeDigest, ""
		n.Lines = digestLines(m.Seats)
	case MsgMismatch:
		n.Kind, n.Seat = NoticeMismatch, ""
		n.Lines = []string{"class: " + string(screen.Abnormal)}
		if versionShape.MatchString(m.Version) {
			n.Lines = append(n.Lines, "version: "+m.Version)
		}
	}
	return n
}

// versionShape is the only Claude Code version text a notice carries: digits and dots.
var versionShape = regexp.MustCompile(`^[0-9.]{1,20}$`)

// idUnsafe is what an episode id may not hold: teamchat takes letters, digits and . _ - only.
var idUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// episodeID is one token for a seat's episode, from its seat and when the episode began, so a
// resend of the same notice is the same notice. It is at most 80 characters of letters, digits and
// . _ - .
func episodeID(kind NoticeKind, m Message) string {
	id := string(kind) + "-" + strconv.FormatInt(m.Since.Unix(), 10) + "-" + idUnsafe.ReplaceAllString(m.To+"-"+m.SeatID, "-")
	if len(id) > 80 {
		// A cut id could collide with another; the hash of the whole keeps them apart.
		sum := sha256.Sum256([]byte(id))
		id = id[:71] + "-" + hex.EncodeToString(sum[:4])
	}
	return id
}

// causeWord is a cause as teamchat's closed set of causes spells it: the launcher prompt is
// "prompt" there.
func causeWord(c Cause) string {
	if c == CausePrompt {
		return "prompt"
	}
	return string(c)
}

// digestLines are the true count of raised seats, then up to maxDigestSeats of their handles: a
// digest never grows past what teamchat accepts, and its count never hides that it is cut short.
func digestLines(seats []SeatLine) []string {
	lines := []string{fmt.Sprintf("count: %d", len(seats))}
	size := len(lines[0]) + 1
	for _, s := range seats {
		// A seat whose handle is not known cannot be named, and a blank line would refuse the whole
		// digest; it stays in the count.
		if s.Seat == "" {
			continue
		}
		line := "seat: " + s.Seat
		if len(lines)-1 >= maxDigestSeats || size+len(line)+1 > maxDigestBytes {
			break
		}
		lines = append(lines, line)
		size += len(line) + 1
	}
	return lines
}

// sinceText is how long a seat has been off the normal screen as teamchat's duration grammar has
// it: digits and one unit, seconds under a minute, minutes under an hour, then hours.
func sinceText(since, now time.Time) string {
	if since.IsZero() {
		return "0s"
	}
	d := max(now.Sub(since), 0)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return fmt.Sprintf("%dh", int(d/time.Hour))
}

// limits are the line and byte bounds a notice of this kind is held to.
func limits(k NoticeKind) (lines, bytes int) {
	if k == NoticeDigest {
		return maxDigestSeats + 1, maxDigestBytes
	}
	return maxNoticeLines, maxNoticeBytes
}

// Deliver formats a message and hands it to the bus. A send that fails is an error for the caller,
// never a skip.
func Deliver(ctx context.Context, bus Bus, m Message, now time.Time, d Detail) error {
	n := Format(m, now, d)
	maxLines, maxBytes := limits(n.Kind)
	if len(n.Lines) > maxLines || len(n.Text()) > maxBytes {
		return fmt.Errorf("the %s notice for %q is over the notice limits (%d lines, %d bytes)", m.Kind, m.Seat, len(n.Lines), len(n.Text()))
	}
	if err := bus.Notify(ctx, n); err != nil {
		return fmt.Errorf("the %s notice for %q was not delivered: %w", m.Kind, m.Seat, err)
	}
	return nil
}
