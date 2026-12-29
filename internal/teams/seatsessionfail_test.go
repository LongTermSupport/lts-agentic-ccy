package teams

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// What `seats conversation --session <name> --set <id>` does where something it needs is absent
// or cannot be read: it says why and writes nothing. team-a has a seat in the checkout's pool;
// team-b, the team of otherTeamSession, has none.

const seatRecords = ".claude/ccy/seat-conversations"

func TestSeatsBySessionNameAcceptATeamWithASeatRecordAndNoPoolSeat(t *testing.T) {
	c := sessionCase(t)
	const gone = "1a2b3c4d-5e6f-4071-8293-a4b5c6d7e8f9"
	err := conversation.RecordSeatsOf(membership.KindCcy, c.checkout, "1@team-b", gone,
		conversation.SourceExit, 1791000000000)
	if err != nil {
		t.Fatal(err)
	}
	c.mustSet(t, []string{sessionFlag, otherTeamSession, "--set", seatConvID})
}

func TestSeatsBySessionNameRefuseARecordWithNoTeamsList(t *testing.T) {
	c := sessionCase(t)
	const name = "ccy-proj"
	c.declare(t, registry.Record{Name: name, Dir: c.checkout, Prefix: membership.KindCcy})
	c.mustRefuse(t, name, c.where.Getenv, "names no seat")
}

func TestSeatsBySessionNameRefuseACCRecordOutsideAnyCheckout(t *testing.T) {
	c := sessionCase(t)
	const name = "cc-proj"
	c.declare(t, registry.Record{
		Name: name, Dir: t.TempDir(), Prefix: membership.KindCC, Args: []string{"--teams", "1@team-a"},
	})
	c.mustRefuse(t, name, c.where.Getenv, "is not in a git checkout")
}

func TestSeatsBySessionNameReportUnreadableSeatRecords(t *testing.T) {
	c := sessionCase(t)
	plantFile(t, filepath.Join(c.checkout, seatRecords, "team-b"))
	c.mustRefuse(t, otherTeamSession, c.where.Getenv, "the seat records of team team-b")
}

func TestSeatsBySessionNameReportNoStateHome(t *testing.T) {
	c := sessionCase(t)
	getenv := func(k string) string {
		if k == "HOME" {
			return ""
		}
		return c.where.Getenv(k)
	}
	c.mustRefuse(t, c.rec.Name, getenv, "the state home")
}

func TestSeatsBySessionNameReportAnUnreadableWorkingDirectory(t *testing.T) {
	c := sessionCase(t)
	before := tree(t, c.checkout)
	cmd, out, errOut := seatConversation(c.checkout)
	cmd.Getenv = c.where.Getenv
	cmd.Getwd = func() (string, error) { return "", errors.New("made-up directory failure") }
	code := cmd.Run([]string{sessionFlag, c.rec.Name, "--set", seatConvID})
	want := "--session: the working directory: made-up directory failure"
	if code != term.ExitFailure || out.Len() != 0 || !strings.Contains(errOut.String(), want) {
		t.Errorf("exit %d, stdout %q, want a refusal saying %q: %s",
			code, out.String(), want, errOut.String())
	}
	if !maps.Equal(before, tree(t, c.checkout)) {
		t.Error("something was written")
	}
}

func TestSeatsBySessionNameReportARegistryThatCannotBeLocated(t *testing.T) {
	c := sessionCase(t)
	getenv := func(string) string { return "" }
	_, err := registry.Dir(getenv)
	if err == nil {
		t.Fatal("the registry has a location with no environment")
	}
	c.mustRefuse(t, c.rec.Name, getenv, "--session: "+err.Error())
}

// The seats' records cannot be written where their lock is a directory: no id is printed.
func TestSeatsBySessionNameRefuseWhenTheSeatRecordsCannotBeWritten(t *testing.T) {
	c := sessionCase(t)
	if err := os.MkdirAll(filepath.Join(c.checkout, seatRecords, ".lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	c.mustRefuse(t, c.rec.Name, c.where.Getenv, "seat-record lock")
}

// sessionCase is a refused teamed ccy restore beside otherTeamSession's record.
func sessionCase(t *testing.T) refusedRestore {
	t.Helper()
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a"})
	c.declare(t, registry.Record{
		Name: otherTeamSession, Dir: c.checkout, Prefix: membership.KindCcy,
		Args: []string{"--teams", "1@team-b"},
	})
	return c
}

// declare writes rec as a session record to restore.
func (c refusedRestore) declare(t *testing.T, rec registry.Record) {
	t.Helper()
	rec.Launcher, rec.Restore = "/usr/local/bin/"+rec.Prefix, true
	if err := c.store.Write(rec); err != nil {
		t.Fatal(err)
	}
}

// mustRefuse runs the session form for name and asserts it fails saying reason, prints no id and
// leaves the checkout's files as they were.
func (c refusedRestore) mustRefuse(t *testing.T, name string, getenv func(string) string, reason string) {
	t.Helper()
	before := tree(t, c.checkout)
	cmd, out, errOut := seatConversation(c.checkout)
	cmd.Getenv = getenv
	code := cmd.Run([]string{sessionFlag, name, "--set", seatConvID})
	if code != term.ExitFailure || out.Len() != 0 {
		t.Errorf("exit %d, stdout %q, want a refusal: %s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), reason) {
		t.Errorf("the refusal does not say %q: %s", reason, errOut.String())
	}
	if !maps.Equal(before, tree(t, c.checkout)) {
		t.Error("something was written")
	}
}

// plantFile puts a regular file at path, where a directory is looked for.
func plantFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("made up\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}
