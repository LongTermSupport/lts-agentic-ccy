package sessions

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccycheckout"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/config"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/v2decl"
	teamdeclare "github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// SeatFact is what a team says of one seat, either of Nickname and Role "" where this host cannot
// say, and Why then the reason there is no Role.
type SeatFact struct{ Nickname, Role, Why string }

// SeatFacts reads what the teams say of their seats. One value serves one draw.
type SeatFacts interface {
	// Of is what team says of handle. With an error it still answers what could be read.
	Of(team, handle string) (SeatFact, error)
}

// seatListWidth is the width a seat's line of --list is wrapped to.
const seatListWidth = 80

// hostFacts reads the nickname from this host's team declaration and the role from the team's
// status record, each once. A host that has neither says nothing.
type hostFacts struct {
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	declared bool
	teams    []teamdeclare.Team
	declErr  error
	records  map[string]recordedRoles
}

// recordedRoles is each member's role by handle from one team's status record, or why the whole
// record gives none.
type recordedRoles struct {
	roles map[string]string
	why   string
	err   error
}

func hostSeatFacts(getenv func(string) string, readFile func(string) ([]byte, error)) SeatFacts {
	return &hostFacts{getenv: getenv, readFile: readFile, records: map[string]recordedRoles{}}
}

func (f *hostFacts) Of(team, handle string) (SeatFact, error) {
	if !f.declared {
		f.declared = true
		f.teams, f.declErr = f.declaration()
	}
	var fact SeatFact
	for _, t := range f.teams {
		if t.ID.String() == team {
			fact.Nickname = t.Nicknames[handle]
		}
	}
	rec, read := f.records[team]
	if !read {
		rec = f.record(team)
		f.records[team] = rec
	}
	fact.Role = rec.roles[handle]
	if fact.Role == "" {
		fact.Why = cmp.Or(rec.why, "the team's record has no such seat")
	}
	return fact, errors.Join(f.declErr, rec.err)
}

// declaration is the teams of this host's host_vars, none where there is no checkout or no file.
func (f *hostFacts) declaration() ([]teamdeclare.Team, error) {
	hostVars := f.getenv("CCY_TEAMS_HOST_VARS")
	if hostVars == "" {
		root, err := ccycheckout.Read(f.readFile, f.getenv)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		hostVars = config.Load(root, f.getenv).HostVars
	}
	d, err := v2decl.Load(hostVars)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return d.Teams, nil
}

// noRecord is a team this host holds no status record of.
const noRecord = "no record of the team on this host"

// unreadable is why a failed read of a record gives no role: the kind of failure and never its
// text, which the warning carries, so a card's line stays a line.
func unreadable(err error) string {
	kind := "not a valid record"
	var file *fs.PathError
	if errors.As(err, &file) {
		kind = file.Err.Error()
	}
	return "team record unreadable: " + kind
}

// record is the roles of team's status record, a member's duty before its role: a host seat is a
// worker to the room and a host to the team. status.Read refuses a row with an empty role or an
// empty duty, so a listed seat always has a role. A team whose name is no teamchat id (an
// agent-bus team) has no record.
func (f *hostFacts) record(team string) recordedRoles {
	id, idErr := paths.ParseTeamID(team)
	if idErr != nil {
		return recordedRoles{why: noRecord}
	}
	rec, found, err := status.Read(f.getenv("CCY_TEAMS_TEAMCHAT_ROOT")+paths.StatusFile(id), id)
	if err != nil {
		return recordedRoles{why: unreadable(err), err: fmt.Errorf("the status record of team %s: %w", team, err)}
	}
	if !found {
		return recordedRoles{why: noRecord}
	}
	roles := map[string]string{}
	for _, m := range rec.Members {
		roles[m.Handle] = m.Role
		if m.Duty != nil {
			roles[m.Handle] = string(*m.Duty)
		}
	}
	return recordedRoles{roles: roles}
}

// shortHandle is handle without its host part; a seat name that is no handle is itself.
func shortHandle(handle string) string {
	if h, ok := proto.ParseHandle(handle); ok {
		return h.Short()
	}
	return handle
}

// ambiguous is each team and short handle that two different listed handles share.
func ambiguous(rows []tableRow) map[[2]string]bool {
	seen := map[[2]string]string{}
	out := map[[2]string]bool{}
	for _, r := range rows {
		for _, t := range r.Teams {
			key := [2]string{t.Team, shortHandle(t.Handle)}
			if first, ok := seen[key]; ok && first != t.Handle {
				out[key] = true
			}
			seen[key] = t.Handle
		}
	}
	return out
}

// withSeats gives each row its seat lines, in parts: team, the seat's nickname and handle, its
// role. What cannot be read is said once, and the line keeps what is known.
func (a *App) withSeats(rows []tableRow) []tableRow {
	facts := a.Seats()
	shared := ambiguous(rows)
	said := map[string]bool{}
	for i := range rows {
		for _, t := range rows[i].Teams {
			fact, err := facts.Of(t.Team, t.Handle)
			if err != nil && !said[err.Error()] {
				said[err.Error()] = true
				a.sayf("Warning: %v\n", err)
			}
			rows[i].Seats = append(rows[i].Seats, seatParts(t, fact, shared))
		}
	}
	return rows
}

func seatParts(t TeamRole, fact SeatFact, shared map[[2]string]bool) []string {
	who := t.Handle
	if !shared[[2]string{t.Team, shortHandle(who)}] {
		who = shortHandle(who)
	}
	// The declaration's reader refuses a bad label; this keeps one off the terminal whatever
	// source answered.
	if proto.ValidNickname(fact.Nickname) {
		who = fact.Nickname + " (" + who + ")"
	}
	role := shownRole(t.Role, fact)
	if who == "" {
		return []string{printable(t.Team), printable(role)}
	}
	return []string{printable(t.Team), printable(who), printable(role)}
}

// shownRole is the team's answer, else the session record's copy marked as that, else why there
// is neither. hostFacts always gives Why where it gives no Role; a reader that says nothing at
// all leaves the copy as it is.
func shownRole(recorded string, fact SeatFact) string {
	switch {
	case fact.Role != "":
		return fact.Role
	case recorded != "" && fact.Why != "":
		return recorded + " (from the session's record)"
	case recorded != "":
		return recorded
	case fact.Why != "":
		return noRole + ": " + fact.Why
	}
	return noRole
}

// printable is s with nothing that would steer a terminal: a keeper's report and a record are
// another program's text.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}

// wrapParts joins parts with " · " into lines of at most width, breaking only between parts.
func wrapParts(first, next string, parts []string, width int) []string {
	var lines []string
	line := first + parts[0]
	for _, p := range parts[1:] {
		if joined := line + " · " + p; utf8.RuneCountInString(joined) <= width {
			line = joined
			continue
		}
		lines = append(lines, line)
		line = next + p
	}
	return append(lines, line)
}
