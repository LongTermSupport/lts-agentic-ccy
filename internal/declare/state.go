package declare

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	busdeclare "github.com/LongTermSupport/lts-agentic-ccy/internal/bus/declare"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// The two reasons a team needs a decision, a STATUS line's detail.
const (
	detailAbsent     = "absent"
	detailUndeclared = "undeclared"
)

// Overview is Declared and each team's state: the declared teams in file order, then the
// undeclared teams with a stamp in appliedDir. installed names the teams that have a
// homeserver unit. A team declared present is built when it has a stamp or a unit; one declared
// absent needs a decision while its stamp is there, and is removed without it.
func (c *Client) Overview(ctx context.Context, appliedDir string, installed []string) ([]Team, []Status, error) {
	teams, err := c.Declared(ctx)
	if err != nil {
		return nil, nil, err
	}
	stamped, err := stampedTeams(appliedDir)
	if err != nil {
		return nil, nil, err
	}
	states := make([]Status, 0, len(teams))
	declared := map[string]bool{}
	for _, team := range teams {
		declared[team.Name] = true
		built := slices.Contains(stamped, team.Name)
		st := Status{Team: team.Name, State: ApplyUnbuilt}
		switch {
		case !team.Present && built:
			st.State, st.Detail = ApplyDecide, detailAbsent
		case !team.Present:
			st.State = ApplyRemoved
		case built || slices.Contains(installed, team.Name):
			st.State = ApplyBuilt
		}
		states = append(states, st)
	}
	for _, name := range stamped {
		if !declared[name] {
			states = append(states, Status{Team: name, State: ApplyDecide, Detail: detailUndeclared})
		}
	}
	return teams, states, nil
}

// stampedTeams is the teams that have a <team>.json stamp in dir, sorted; a missing directory
// holds none.
func stampedTeams(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the applied-state directory %s: %w", dir, err)
	}
	var teams []string
	for _, e := range entries {
		if team, ok := strings.CutSuffix(e.Name(), ".json"); ok && team != "" {
			teams = append(teams, team)
		}
	}
	return teams, nil
}

// Remove declares the team absent; purge also marks its data for deletion. The file as it was
// is kept beside it, and both keep its mode.
func (c *Client) Remove(_ context.Context, team string, purge bool) (Change, error) {
	text, err := busdeclare.Read(c.File, c.readFile)
	if err != nil {
		return Change{}, fromReader(err)
	}
	edited, err := busdeclare.MarkAbsent(text, team, purge)
	if err != nil {
		return Change{}, fromReader(err)
	}
	backup, err := c.replace(edited)
	if c.Edited != nil {
		c.Edited()
	}
	if err != nil {
		return Change{}, err
	}
	if _, err = fmt.Fprintf(c.stderr(), "The file as it was is kept at %s.\n", backup); err != nil {
		return Change{}, fmt.Errorf("saying where the backup of %s is: %w", c.File, err)
	}
	what := "absent, its data kept (purge: false)"
	if purge {
		what = "absent, its data deleted (purge: true)"
	}
	return Change{Changed: true, Text: "team " + team + " " + what + ", in " + c.File}, nil
}

// readFile is ReadFile, or os.ReadFile when that is not set.
func (c *Client) readFile(path string) ([]byte, error) {
	if c.ReadFile != nil {
		return c.ReadFile(path)
	}
	return os.ReadFile(filepath.Clean(path))
}

// replace backs the host_vars up beside itself,then replaces it whole with text; it returns
// the backup's path.
func (c *Client) replace(text string) (string, error) {
	info, err := os.Stat(c.File)
	if err != nil {
		return "", fmt.Errorf("looking at %s: %w", c.File, err)
	}
	original, err := c.readFile(c.File)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", c.File, err)
	}
	now := time.Now().UTC()
	backup := fmt.Sprintf("%s.backup.%s%06dZ", c.File, now.Format("20060102T150405"), now.Nanosecond()/1000)
	mode := info.Mode().Perm()
	if err = fsx.WriteAtomic(backup, "backup of the host_vars", original, mode); err != nil {
		return "", err
	}
	return backup, fsx.WriteAtomic(c.File, "host_vars", []byte(text), mode)
}
