package sessions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/heldsession"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/imagecontext"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const unknownColumn = "unknown"

// tableRow is one session as the table and the picker show it.
type tableRow struct {
	Name     string
	Attached int
	Dir      string
	Network  string
	Token    string
	Keys     string
	CPU      string
	// Dead is that every pane of the session is dead: a failed start's "did not start" pane.
	Dead bool
	// Teams is each team the session is a seat of, TeamsErr why they could not be read, and
	// Seats each of those seats' line in parts (withTeams).
	Teams    []TeamRole
	TeamsErr string
	Seats    [][]string
	// Image is the labels of the session's container, and Listed whether an engine listed one.
	Image  imagecontext.Image
	Listed bool
}

// stateWord is what the row's state column says.
func (r tableRow) stateWord() string { return heldsession.StateWord(r.Dead, r.elsewhere()) }

// elsewhere says whether another terminal is on the session. The picker acts on this, never
// on the row's text, so a directory or name that spells "open elsewhere" cannot fool it.
func (r tableRow) elsewhere() bool { return r.Attached != 0 }

// text is the row in the house format. A directory under home reads with "~".
func (r tableRow) text(home string) string {
	return fullRow(r.Name, r.stateWord(), r.CPU, r.Network, r.Token, r.Keys, term.AbbrevHome(r.Dir, home))
}

// fullRow is the layout shared by the rows and the heading above them. The last column is not
// padded.
func fullRow(name, state, cpu, network, token, keys, dir string) string {
	return fmt.Sprintf("%-28s  %-15s  %5s  %-22s  %-16s  %-16s  %s", name, state, cpu, network, token, keys, dir)
}

// heading is the column titles over the rows.
func heading() string {
	return fullRow("SESSION", "STATE", "CPU", "NETWORK", "TOKEN", "SSH KEY", "DIRECTORY")
}

// rows is every session as a table row. The network, token, key and CPU columns come from one
// pass over the host, not one lookup per row; a probe that fails leaves them reading "unknown"
// on every row, because a blank one would be read as "none". The reason is on stderr. A
// session list that cannot be read is an error: it must not pass for "no sessions".
func (a *App) rows(ctx context.Context) ([]tableRow, error) {
	byName := map[string]tableRow{}
	details, err := a.Probe.Detail(ctx)
	if err != nil {
		a.failErr(err)
		a.sayf("The CPU, network, token and SSH key columns read 'unknown' for every session — see the error above.\n")
	}
	for _, d := range details {
		byName[d.Session] = tableRow{Network: d.Network, Token: d.Token, Keys: d.Keys, CPU: d.CPU, Image: d.Image, Listed: d.Listed}
	}
	sessions, err := a.Tmux.List(ctx)
	if err != nil {
		a.failErr(err)
		return nil, errReported
	}
	dead, err := a.Tmux.DeadSessions(ctx)
	if err != nil {
		a.failErr(err)
		a.sayf("A session that holds only a failed start's dead pane reads as detached — see the error above.\n")
	}
	rows := make([]tableRow, 0, len(sessions))
	for _, s := range sessions {
		r, found := byName[s.Name]
		if !found {
			r = tableRow{Network: unknownColumn, Token: unknownColumn, Keys: unknownColumn, CPU: unknownColumn}
		}
		r.Name, r.Attached, r.Dir, r.Dead = s.Name, s.Attached, s.Path, dead[s.Name]
		rows = append(rows, r)
	}
	return rows, nil
}

// imageMarker gives the line to put under a row whose container runs an image that differs from
// the installed release, and says once why no row can be compared. A label an image does not have
// cannot be compared, and is not a difference. It changes no session.
func (a *App) imageMarker(rows []tableRow) func(tableRow) []string {
	none := func(tableRow) []string { return nil }
	if !slices.ContainsFunc(rows, func(r tableRow) bool { return r.Listed }) {
		return none
	}

	installed, err := a.InstalledImage()
	if err != nil {
		a.sayf("The images of the sessions cannot be compared with the installed release: %s\n", err)
		return none
	}

	return func(r tableRow) []string {
		var differs []string
		if r.Image.Hash != "" && r.Image.Hash != installed.Hash {
			differs = append(differs, "content")
		}
		if r.Image.Version != "" && r.Image.Version != installed.Version {
			differs = append(differs, "container version")
		}
		if len(differs) == 0 {
			return nil
		}

		return []string{"  image differs from the installed release (" + strings.Join(differs, ", ") +
			"): a new session gets the installed one"}
	}
}

// list prints the heading and the rows on stdout, each with its seats' lines under it, with no
// terminal needed.
func (a *App) list(ctx context.Context) term.ExitCode {
	rows, err := a.rows(ctx)
	if err != nil {
		return term.ExitFailure
	}
	if len(rows) == 0 {
		a.sayf("No CCY or cc sessions are running.\n")
		return term.ExitOK
	}
	home := a.Getenv("HOME")
	lines := make([]string, 0, len(rows))
	said := map[string]bool{}
	mark := a.imageMarker(rows)
	for _, r := range a.withTeams(rows) {
		lines = append(lines, r.text(home))
		lines = append(lines, mark(r)...)
		if r.TeamsErr != "" {
			if !said[r.TeamsErr] {
				said[r.TeamsErr] = true
				a.sayf("The teams of a session cannot be read: %s\n", r.TeamsErr)
			}
			lines = append(lines, "  teams unknown")
		}
		for _, seat := range r.Seats {
			lines = append(lines, wrapParts("  ", "    ", seat, seatListWidth)...)
		}
	}
	a.out(heading() + "\n" + strings.Join(lines, "\n") + "\n")
	return term.ExitOK
}
