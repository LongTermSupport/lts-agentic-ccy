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

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/fifotest"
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

// A stamp is found by its name alone: one that is a FIFO is never opened, so it cannot block
// (issue 195).
func TestOverviewNeverOpensAStamp(t *testing.T) {
	c, notes := stateClient(t, "agent_bus_teams:\n  - team: bare\n")
	dir := t.TempDir()
	opened := fifotest.Plant(t, filepath.Join(dir, "bare.json"))
	teams, states, err := c.Overview(t.Context(), dir, nil)
	if err != nil || len(teams) != 1 || !slices.Equal(states, []Status{{Team: "bare", State: ApplyBuilt}}) || notes.Len() != 0 {
		t.Fatalf("teams %+v, states %+v, err %v", teams, states, err)
	}
	if opened() {
		t.Error("the stamp was opened")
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

// wroteNothing fails when the host_vars is not text or a backup of it was left.
func wroteNothing(t *testing.T, file, text string) {
	t.Helper()
	after, err := os.ReadFile(filepath.Clean(file))
	if err != nil || string(after) != text {
		t.Errorf("err %v, file %q", err, after)
	}
	backups, err := filepath.Glob(file + ".backup.*")
	if err != nil || len(backups) != 0 {
		t.Errorf("err %v, backups %q", err, backups)
	}
}

func TestRemoveRefusesAHostVarsThatChangedWhileItWasEdited(t *testing.T) {
	const before = "agent_bus_teams:\n  - team: alpha\n"
	c, notes := stateClient(t, before)
	reads := 0
	c.ReadFile = func(path string) ([]byte, error) {
		reads++
		text, err := os.ReadFile(filepath.Clean(path))
		if reads > 1 {
			text = append(text, "added_meanwhile: true\n"...)
		}
		return text, err
	}
	change, err := c.Remove(t.Context(), "alpha", false)
	if !errors.Is(err, ErrRefused) || change.Changed || notes.Len() != 0 || !strings.Contains(err.Error(), "changed while") {
		t.Fatalf("change %+v, err %v", change, err)
	}
	wroteNothing(t, c.File, before)
}

func TestRemoveOfATeamAlreadyDeclaredSoWritesNothing(t *testing.T) {
	const before = "agent_bus_teams:\n  - team: alpha\n    state: 'absent' # taken down\n    purge: false\n"
	c, notes := stateClient(t, before)
	edited := 0
	c.Edited = func() { edited++ }
	change, err := c.Remove(t.Context(), "alpha", false)
	want := "team alpha absent, its data kept (purge: false), in " + c.File
	if err != nil || change.Changed || change.Text != want || edited != 0 || notes.Len() != 0 {
		t.Fatalf("change %+v, err %v, edited %d, notes %q", change, err, edited, notes.String())
	}
	wroteNothing(t, c.File, before)
}

func TestRemoveRefusesAHostVarsThatIsASymbolicLink(t *testing.T) {
	const before = "agent_bus_teams:\n  - team: alpha\n"
	c, notes := stateClient(t, before)
	target := c.File
	c.File = filepath.Join(t.TempDir(), "localhost.yml")
	if err := os.Symlink(target, c.File); err != nil {
		t.Fatal(err)
	}
	change, err := c.Remove(t.Context(), "alpha", false)
	if !errors.Is(err, ErrRefused) || change.Changed || notes.Len() != 0 || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("change %+v, err %v", change, err)
	}
	info, err := os.Lstat(c.File)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("err %v, info %v", err, info)
	}
	wroteNothing(t, c.File, before)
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
