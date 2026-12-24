package teams

import (
	"io"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/engine"
)

const relabelOwnerUsage = "internal relabel-owner-args <uid-map> <gid-map>"

// relabelOwnerArgs is `internal relabel-owner-args`, the launcher's relabel preflight: the find
// predicates (engine.ForeignOwnerArgs) for the two id maps of podman's user namespace, one word
// per line.
func (a *App) relabelOwnerArgs(args []string) term.ExitCode {
	if len(args) != 2 {
		return a.usageError("usage: ccy-teams " + relabelOwnerUsage + ".")
	}
	uids, err := engine.ParseUIDMap(args[0])
	if err != nil {
		return a.fail("the uid map: " + err.Error())
	}
	gids, err := engine.ParseUIDMap(args[1])
	if err != nil {
		return a.fail("the gid map: " + err.Error())
	}
	preds, err := engine.ForeignOwnerArgs(uids, gids)
	if err != nil {
		return a.fail(err.Error())
	}
	if _, err := io.WriteString(a.Payload, strings.Join(preds, "\n")+"\n"); err != nil {
		return a.fail(err.Error())
	}
	return term.ExitOK
}
