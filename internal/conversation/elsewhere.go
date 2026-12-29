package conversation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/discover"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
)

// elsewhere is a conversation record of rec's checkout under another session name (or under its
// own name on the other system): the session it names, the record's path, and its conversation
// id, or why the record could not be read.
type elsewhere struct {
	name, checkout, path, id string
	err                      error
}

// recordedElsewhere is every agent-bus conversation record of rec's checkout that may be rec's
// own under an earlier name (fedora-desktop#431): a rename, or a move of its teams to teamchat,
// changes the key a restore finds the conversation by, and leaves the record under the old one.
// A record counts when it names a conversation whose transcript is here (one that never took a
// turn has nothing to resume) or cannot be read (it might be rec's); one that another session
// record of the registry owns is that session's, never rec's, and the path rec's own lookup read
// is not elsewhere. A teamchat session's own state under another name is not searched: its clean
// end carries its conversation into its seats' records, which StartPlan reads.
func recordedElsewhere(rec registry.Record, where Where) ([]elsewhere, error) {
	own, err := Locate(rec, where.Getenv)
	if err != nil {
		return nil, err
	}
	checkout, err := CheckoutOf(rec)
	if err != nil {
		return nil, err
	}
	owned, err := ownedNames(rec.Name, where.Getenv)
	if err != nil {
		return nil, err
	}
	dir := membership.SessionDir(checkout, "")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not list the session records of %s: %w", dir, err)
	}
	var found []elsewhere
	for _, e := range entries {
		if !e.IsDir() || !membership.ValidSession(e.Name()) || owned[e.Name()] {
			continue
		}
		probe := registry.Record{Name: e.Name(), Dir: rec.Dir, Prefix: rec.Prefix, Args: busArgs(rec.Prefix)}
		loc, err := Locate(probe, where.Getenv)
		if err != nil {
			return nil, err
		}
		if loc.Path == own.Path {
			continue
		}
		r, err := readRecorded(probe, where)
		switch {
		case errors.Is(err, errNotRecorded), errors.Is(err, errNoTranscript):
			continue
		case err != nil:
			found = append(found, elsewhere{name: e.Name(), checkout: checkout, path: loc.Path, err: err})
		default:
			found = append(found, elsewhere{name: e.Name(), checkout: checkout, path: loc.Path, id: r.id})
		}
	}
	return found, nil
}

// busArgs is a launch on the agent team bus with no team, for a probe Locate reads as agent-bus:
// ccy carries the bus unless told not to, cc only when asked.
func busArgs(prefix string) []string {
	if prefix == membership.KindCC {
		return []string{"--bus"}
	}
	return nil
}

// ownedNames is the names of the registry's session records other than self, and the file
// names of those it cannot read: a conversation recorded under one is that session's.
func ownedNames(self string, getenv func(string) string) (map[string]bool, error) {
	dir, err := registry.Dir(getenv)
	if err != nil {
		return nil, err
	}
	reading, err := registry.New(dir).ReadAll()
	if err != nil && !errors.Is(err, syscall.ENOTDIR) {
		return nil, err
	}
	owned := map[string]bool{}
	for _, r := range reading.Records {
		owned[r.Name] = r.Name != self
	}
	for _, p := range reading.Problems {
		if name := filepath.Base(p.File); name != self {
			owned[name] = true
		}
	}
	return owned, nil
}

// elsewhereError is StartPlan's refusal of rec, whose own lookup found nothing (err), while its
// checkout records the conversations found under other names, or under rec's own on the other
// system: each is named, with how to resume it as rec's and, when none is under rec's own name,
// how to start rec fresh on purpose. A conversation under rec's own name has no such way:
// retire-conversation moves no record of a session that has a session record.
func elsewhereError(rec registry.Record, err error, found []elsewhere, getenv func(string) string) error {
	lines := make([]string, 0, len(found))
	for _, f := range found {
		if f.err != nil {
			lines = append(lines, fmt.Sprintf("  %s: %s cannot be read: %v", f.name, f.path, f.err))
			continue
		}
		lines = append(lines, fmt.Sprintf("  %s: conversation %s (%s)", f.name, f.id, f.path))
	}
	id := "<id>"
	if len(found) == 1 && found[0].err == nil {
		id = found[0].id
	}
	ways := resumeAsOwn(rec, found[0].checkout, id, getenv)
	if !slices.ContainsFunc(found, func(f elsewhere) bool { return f.name == rec.Name }) {
		ways += "\n" + freshOnPurpose(rec, found)
	}
	return &ElsewhereError{Err: fmt.Errorf("%s: %w; it is not started fresh: this checkout records a conversation under another session name "+
		"(or under this one on the other system), which a rename or a move of its teams to teamchat leaves behind, so it may be this session's:\n%s\n%s",
		rec.Name, err, strings.Join(lines, "\n"), ways)}
}

// resumeAsOwn is how to resume conversation id of checkout as rec's: for a teamed session the
// repair of its seats, by team where the seat records give rec's own seats by team name and by
// session name otherwise, or what is missing for either; for any other, the launcher's --resume.
func resumeAsOwn(rec registry.Record, checkout, id string, getenv func(string) string) string {
	teams := membership.Teams(discover.RecordTeams(rec))
	if teams == "" {
		return fmt.Sprintf("  Resume it as %s's: %s --resume %s in %s, and the session records it under its own name", rec.Name, rec.Prefix, id, rec.Dir)
	}
	seats, err := SessionSeats(rec, checkout, getenv)
	if err != nil {
		return fmt.Sprintf("  No command resumes it as %s's: %v", rec.Name, err)
	}
	if recorded, err := SeatsOfTeams(checkout, teams); err == nil && recorded == seats {
		return fmt.Sprintf("  Resume it as %s's: ccy-teams seats conversation %s --set %s, then ccy-sessions restore %s", rec.Name, teams, id, rec.Name)
	}
	return fmt.Sprintf("  Resume it as %s's: in %s, ccy-teams seats conversation --session %s --set %s, then ccy-sessions restore %s",
		rec.Name, checkout, rec.Name, id, rec.Name)
}

// ElsewhereError is StartPlan's refusal of a record whose checkout records a conversation under
// another session name (elsewhereError): the record is not stale, since its message says how to
// resume that conversation as its own or start it fresh on purpose.
type ElsewhereError struct{ Err error }

func (e *ElsewhereError) Error() string { return e.Err.Error() }

func (e *ElsewhereError) Unwrap() error { return e.Err }

// freshOnPurpose is how to start rec fresh when none of found is its conversation, with no
// terminal: each record retired (ccy-sessions retire-conversation), then the restore, which
// starts a marked record fresh; an unmarked ccy record is declared again marked first, with its
// own launch arguments. A cc record is not one declare writes, so it is started by hand.
func freshOnPurpose(rec registry.Record, found []elsewhere) string {
	retire := make([]string, 0, len(found))
	for _, f := range found {
		retire = append(retire, shellword.Join([]string{"ccy-sessions", RetireVerb, f.checkout, f.name}))
	}
	steps := strings.Join(retire, ", ")
	restore := "ccy-sessions restore " + shellword.Quote(rec.Name)
	switch {
	case rec.FreshIfNoConversation:
		steps += ", then " + restore + " starts it fresh"
	case rec.Prefix == membership.KindCcy:
		declare := []string{"ccy-sessions", "declare", "--name", rec.Name, "--fresh-if-no-conversation", "--replace", rec.Dir, "--"}
		if rec.Compose != "" {
			compose, err := registry.ComposeArgs(rec.Compose)
			if err != nil {
				return fmt.Sprintf("  If none is %s's: %s, then declare it again marked --fresh-if-no-conversation", rec.Name, steps)
			}
			declare = append(declare, compose...)
		}
		steps += ", then " + shellword.Join(append(declare, rec.Args...)) + ", then " + restore + " starts it fresh"
	default:
		steps += ", then start a new conversation by hand: " + rec.Prefix + " in " + rec.Dir
	}
	return fmt.Sprintf("  If none is %s's: %s", rec.Name, steps)
}

// RetireVerb is the ccy-sessions subcommand that retires a conversation record no session owns.
const RetireVerb = "retire-conversation"
