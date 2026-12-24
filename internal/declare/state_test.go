package declare

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const stateVars = "agent_bus_teams:\n" +
	"  - team: built\n" +
	"  - team: unit\n" +
	"  - team: bare\n" +
	"  - team: gone\n    state: absent\n" +
	"  - team: going\n    state: absent\n"

// stateClient is a Client over a host_vars of text, with no runner: nothing it does here may
// start a process.
func stateClient(t *testing.T, text string) (*Client, *bytes.Buffer) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "localhost.yml")
	if err := os.WriteFile(file, []byte(text), 0o400); err != nil {
		t.Fatal(err)
	}
	notes := &bytes.Buffer{}
	return &Client{File: file, Err: notes}, notes
}

func stamps(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOverviewWorksOutEachTeamsStateFromTheDeclarationAndTheStamps(t *testing.T) {
	c, notes := stateClient(t, stateVars)
	dir := stamps(t, "built.json", "going.json", "zeta.json", "extra.json", "not-a-stamp")
	teams, states, err := c.Overview(t.Context(), dir, []string{"unit"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Status{
		{Team: "built", State: ApplyBuilt},
		{Team: "unit", State: ApplyBuilt},
		{Team: "bare", State: ApplyUnbuilt},
		{Team: "gone", State: ApplyRemoved},
		{Team: "going", State: ApplyDecide, Detail: "absent"},
		{Team: "extra", State: ApplyDecide, Detail: "undeclared"},
		{Team: "zeta", State: ApplyDecide, Detail: "undeclared"},
	}
	if len(teams) != 5 || !slices.Equal(states, want) || notes.Len() != 0 {
		t.Fatalf("teams %+v\nstates %+v", teams, states)
	}
	if got := states[0].Word(); got != WordBuilt {
		t.Errorf("word %q", got)
	}
}

func TestOverviewWithNoStampDirectoryIsNothingStamped(t *testing.T) {
	c, notes := stateClient(t, "agent_bus_teams:\n  - team: bare\n")
	teams, states, err := c.Overview(t.Context(), filepath.Join(t.TempDir(), "none"), nil)
	if err != nil || len(teams) != 1 || !slices.Equal(states, []Status{{Team: "bare", State: ApplyUnbuilt}}) || notes.Len() != 0 {
		t.Fatalf("teams %+v, states %+v, err %v", teams, states, err)
	}
}

func TestOverviewSaysAStampDirectoryItCannotRead(t *testing.T) {
	c, notes := stateClient(t, stateVars)
	notADir := filepath.Join(stamps(t, "file"), "file")
	teams, states, err := c.Overview(t.Context(), notADir, nil)
	if err == nil || !strings.Contains(err.Error(), notADir) || teams != nil || states != nil || notes.Len() != 0 {
		t.Fatalf("teams %+v, states %+v, err %v", teams, states, err)
	}
}

func TestRemoveEditsTheHostVarsKeepingABackupAndTheMode(t *testing.T) {
	const before = "agent_bus_teams:\n  - team: alpha\n"
	c, notes := stateClient(t, before)
	edited := 0
	c.Edited = func() { edited++ }
	change, err := c.Remove(t.Context(), "alpha", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := "team alpha absent, its data deleted (purge: true), in " + c.File; !change.Changed || change.Text != want || edited != 1 {
		t.Errorf("change %+v, edited %d", change, edited)
	}
	after, err := os.ReadFile(c.File)
	if err != nil || string(after) != before+"    purge: true\n    state: absent\n" {
		t.Errorf("err %v, file %q", err, after)
	}
	backups, err := filepath.Glob(c.File + ".backup.*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("err %v, backups %q", err, backups)
	}
	kept, err := os.ReadFile(backups[0])
	if err != nil || string(kept) != before || notes.String() != "The file as it was is kept at "+backups[0]+".\n" {
		t.Errorf("err %v, backup %q, notes %q", err, kept, notes.String())
	}
	for _, path := range []string{c.File, backups[0]} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o400 {
			t.Errorf("%s: err %v, info %v", path, err, info)
		}
	}
}

func TestARefusedRemoveWritesNothing(t *testing.T) {
	c, notes := stateClient(t, "agent_bus_teams:\n  - team: beta\n")
	change, err := c.Remove(t.Context(), "alpha", false)
	refusal(t, err, ErrUsage, 64, "declare: --team: team alpha is not declared in agent_bus_teams")
	backups, err := filepath.Glob(c.File + ".backup.*")
	if err != nil || len(backups) != 0 || change.Changed || notes.Len() != 0 {
		t.Fatalf("err %v, backups %q, change %+v", err, backups, change)
	}
}
