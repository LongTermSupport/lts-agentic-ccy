package screenwatch

import (
	"fmt"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// Bus is where messages go: a direct message to a coordinator, or the quiet report in the reports
// room. It is teamchat in production and a fake in tests.
type Bus interface {
	Say(to, text string) error
	Report(text string) error
}

// Detail is what a message carries about the seat's screen beyond the message itself. The Excerpt
// can only be built by screen.NewExcerpt, so no raw pane reaches a message; Reset is the usage-limit
// screen's reset time ("" when the screen does not show one).
type Detail struct {
	Excerpt screen.Excerpt
	Reset   string
}

// Format is a message as the plain text teamchat carries: a first line `KIND subject`, then
// `key: value` lines, no markdown.
func Format(m Message, now time.Time, d Detail) string {
	var b strings.Builder
	held := heldFor(m.Since, now)
	switch m.Kind {
	case MsgRaise, MsgRemind:
		formatRaise(&b, m, held, d)
	case MsgClear:
		fmt.Fprintf(&b, "INFO %s: back on a normal screen\n", m.Seat)
		fmt.Fprintf(&b, "was: %s\n", m.Cause)
	case MsgDigest:
		fmt.Fprintf(&b, "WARN digest: %d %s not on a normal screen\n", len(m.Seats), plural(len(m.Seats), "seat"))
		for _, s := range m.Seats {
			fmt.Fprintf(&b, "%s: %s\n", s.Seat, s.Cause)
		}
	case MsgMismatch:
		if m.Version != "" {
			fmt.Fprintf(&b, "WARN classifier mismatch for Claude Code %s: per-seat raises held\n", m.Version)
		} else {
			b.WriteString("WARN classifier mismatch: several seats left the normal screens at once, per-seat raises held\n")
		}
		b.WriteString("action: capture a golden for this Claude Code version\n")
	}
	return b.String()
}

func formatRaise(b *strings.Builder, m Message, held string, d Detail) {
	lead := "not on a normal screen for " + held
	if m.Kind == MsgRemind {
		lead = "still not on a normal screen for " + held
	}
	if m.Cause == CauseUsageLimit {
		lead = "usage limit reached"
	}
	fmt.Fprintf(b, "WARN %s: %s\n", m.Seat, lead)
	fmt.Fprintf(b, "cause: %s\n", m.Cause)
	if m.Cause == CauseUsageLimit {
		reset := d.Reset
		if reset == "" {
			reset = "not shown on the screen"
		}
		fmt.Fprintf(b, "resets: %s\n", reset)
		b.WriteString("action: no relaunch; the token failover keeps its own wait\n")
	}
	if ex := d.Excerpt.String(); ex != "" {
		fmt.Fprintf(b, "screen: %s\n", ex)
	}
	fmt.Fprintf(b, "since: %s\n", m.Since.UTC().Format(time.RFC3339))
	if m.Unproven {
		b.WriteString("note: classifier unproven for this Claude Code version\n")
	}
}

// heldFor is how long, in whole minutes, a seat has been off the normal screen.
func heldFor(since, now time.Time) string {
	mins := max(int(now.Sub(since)/time.Minute), 1)
	if mins >= 60 {
		return fmt.Sprintf("%dh%02dm", mins/60, mins%60)
	}
	return fmt.Sprintf("%dm", mins)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// Deliver formats a message and sends it to its coordinator, or to the reports room when it has no
// coordinator to go to. A send that fails is an error for the caller, never a skip.
func Deliver(bus Bus, m Message, now time.Time, d Detail) error {
	text := Format(m, now, d)
	var err error
	if m.ReportsRoom {
		err = bus.Report(text)
	} else {
		err = bus.Say(m.To, text)
	}
	if err != nil {
		return fmt.Errorf("the %s message for %q was not delivered: %w", m.Kind, m.Seat, err)
	}
	return nil
}
