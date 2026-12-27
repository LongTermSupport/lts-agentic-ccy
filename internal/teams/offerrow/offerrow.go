// Package offerrow is `ccy-teams internal offer-row <name> <attached> <dir> [extra]`: one aligned
// row of the launcher's attach menu. [extra] adds a column before the directory; one not given is
// left out rather than padded.
package offerrow

import (
	"context"
	"fmt"
	"io"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/heldsession"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Server is what a row's state is read from.
type Server interface {
	DeadSessions(ctx context.Context) (map[string]bool, error)
}

// Command prints one row.
type Command struct {
	Server Server
	Home   string
	Stdout io.Writer
	Stderr io.Writer
}

// Run prints the row of args.
func (c Command) Run(ctx context.Context, args []string) term.ExitCode {
	if len(args) < 3 || len(args) > 4 {
		return c.fail(term.ExitUsage, "offer-row takes <name> <attached> <dir> [extra]")
	}
	held, err := c.Server.DeadSessions(ctx)
	if err != nil {
		return c.fail(term.ExitFailure, "whether "+args[0]+" holds a failed start could not be read: "+err.Error())
	}
	state := heldsession.StateWord(held[args[0]], args[1] != "0")
	extra := ""
	if len(args) == 4 && args[3] != "" {
		extra = fmt.Sprintf("%-22s  ", args[3])
	}
	if _, err := fmt.Fprintf(c.Stdout, "%-28s  %-15s  %s%s\n", args[0], state, extra, term.AbbrevHome(args[2], c.Home)); err != nil {
		return c.fail(term.ExitFailure, "the row could not be written: "+err.Error())
	}
	return term.ExitOK
}

// fail says why no row was printed. A failed write of that leaves only the exit code.
func (c Command) fail(code term.ExitCode, why string) term.ExitCode {
	if _, err := fmt.Fprintf(c.Stderr, "ccy-teams: %s.\n", why); err != nil {
		return term.ExitFailure
	}
	return code
}
