package tmuxccy

import (
	"context"
	"fmt"
	"strings"
)

// Born is one session as list-sessions gives its birth: its name, the epoch tmux created it at
// (as tmux printed it) and the directory it started in. A session ended and started again under
// the same name has a new Created, which is how a reader tells the two apart.
type Born struct {
	Name    string
	Created string
	Path    string
	// Over is a session every one of whose panes is over, as Session.Over says.
	Over bool
}

const bornFormat = overMark + "#{session_name}:#{session_created}:#{session_path}"

// Born is every session's birth. No server yet is an empty list; any other failure is real.
func (t *Tmux) Born(ctx context.Context) ([]Born, error) {
	res, err := t.Run(ctx, "list-sessions", "-F", bornFormat)
	if err != nil {
		if goneAnswer(err, serverGone) {
			return nil, nil
		}

		return nil, fmt.Errorf("tmux list-sessions failed: %w", err)
	}

	var born []Born

	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		// A name holds no ':', and the path, which may, is last.
		rest, over := strings.CutPrefix(line, ":")

		fields := strings.SplitN(rest, ":", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("tmux list-sessions: unreadable line %q", line)
		}

		born = append(born, Born{Name: fields[0], Created: fields[1], Path: fields[2], Over: over})
	}

	return born, nil
}
