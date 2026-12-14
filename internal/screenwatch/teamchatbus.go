package screenwatch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The exits of `teamchat notice` (teamchat issue 132, proposed): each says nothing was posted.
const (
	noticeRefused     = 3
	noticeNotOnRoster = 4
	noticeRateLimited = 5
	noticeUnreachable = 6
)

// TeamchatBus posts a notice with teamchat's host-side notice verb: a fact from a host process,
// never a message as the seat. It must run as the host's own user, never from a container.
type TeamchatBus struct {
	runner execx.Runner
}

// NewTeamchatBus is a bus that runs the verb through runner.
func NewTeamchatBus(runner execx.Runner) *TeamchatBus { return &TeamchatBus{runner: runner} }

// Notify posts n. A clear has no kind of its own in the verb: it goes as a stuck notice whose
// lines say the seat is back, so the coordinator reads the end of the episode in the same room.
// Any refusal is an error naming what the exit means, so the caller keeps the notice queued.
func (b *TeamchatBus) Notify(ctx context.Context, n Notice) error {
	kind := n.Kind
	if kind == NoticeCleared {
		kind = NoticeStuck
	}
	args := []string{"notice", "--kind", string(kind)}
	if n.Seat != "" {
		args = append(args, "--seat", n.Seat)
	}
	args = append(args, "--team", n.Team)
	_, err := b.runner.Run(ctx, execx.Cmd{Name: "teamchat", Args: args, Stdin: strings.NewReader(n.Text())})
	if err == nil {
		return nil
	}
	if exit, isExit := errors.AsType[*execx.ExitError](err); isExit {
		return fmt.Errorf("teamchat notice %s: %s: %s", kind, exitMeaning(exit.Code), strings.TrimSpace(exit.Stderr))
	}
	return fmt.Errorf("teamchat notice %s was not run: %w", kind, err)
}

func exitMeaning(code int) string {
	switch code {
	case noticeRefused:
		return "refused, the text failed validation"
	case noticeNotOnRoster:
		return "the seat or team is not on the roster"
	case noticeRateLimited:
		return "rate limited, to be retried later"
	case noticeUnreachable:
		return "teamchat is not reachable"
	}
	return fmt.Sprintf("exit %d", code)
}
