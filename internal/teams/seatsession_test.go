package teams

import (
	"io/fs"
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

// The rows of `seats conversation --session <name> --set <id>` (Plan 00053 E1 to E7): the form
// takes no team, and sets what the seats form sets for the session record's own list.

const sessionFlag = "--session"

// E1: the form is accepted, the session record is unchanged and the restore resumes.
func TestSeatsBySessionNameAreSetAndResumed(t *testing.T) {
	for _, launcher := range []string{membership.KindCcy, membership.KindCC} {
		t.Run(launcher, func(t *testing.T) {
			c := refuse(t, madeUp{launcher: launcher, list: "1@team-a"})
			c.runSeatsCommand(t, []string{sessionFlag, c.rec.Name, "--set", seatConvID})
		})
	}
}

// E2: what the form writes is, byte for byte, what the seats form writes for the record's list.
func TestSeatsBySessionNameWriteWhatTheSeatsFormWrites(t *testing.T) {
	for _, launcher := range []string{membership.KindCcy, membership.KindCC} {
		t.Run(launcher, func(t *testing.T) {
			c := refuse(t, madeUp{launcher: launcher, list: "1@team-a"})
			before := tree(t, c.checkout)
			c.mustSet(t, []string{"1@team-a", "--set", seatConvID})
			byList := tree(t, c.checkout)
			if maps.Equal(before, byList) {
				t.Fatal("the seats form wrote nothing")
			}
			putBack(t, c.checkout, before, byList)
			c.mustSet(t, []string{sessionFlag, c.rec.Name, "--set", seatConvID})
			if bySession := tree(t, c.checkout); !maps.Equal(byList, bySession) {
				t.Fatalf("by session name the checkout holds %q, by seats %q", bySession, byList)
			}
		})
	}
}

// The strict twins that are refused with a reason, nothing written: E1's (no such record), E2's
// (another checkout), E3 (a record naming no seat), E4 (cc below the top) and E7 (a record of a
// team the checkout has no seat of).
func TestSeatsBySessionNameAreRefused(t *testing.T) {
	const absent, otherTeam = "ccy-nobody-proj-1", "ccy-team-b-proj-1"
	cases := map[string]struct {
		m     madeUp
		name  func(c refusedRestore) string
		from  func(t *testing.T, c refusedRestore) string
		wants func(c refusedRestore) []string
	}{
		"no record of that name": {
			m:     madeUp{launcher: membership.KindCcy, list: "1@team-a"},
			name:  func(refusedRestore) string { return absent },
			wants: func(refusedRestore) []string { return []string{absent, "no session record"} },
		},
		"a record of another checkout": {
			m:     madeUp{launcher: membership.KindCcy, list: "1@team-a"},
			from:  func(t *testing.T, _ refusedRestore) string { return gitCheckout(t) },
			wants: func(c refusedRestore) []string { return []string{c.rec.Name, c.rec.Dir} },
		},
		"a record naming no seat": {
			m:     madeUp{launcher: membership.KindCcy, list: "team-a"},
			wants: func(c refusedRestore) []string { return []string{c.rec.Name, "team-a"} },
		},
		"a cc record below the checkout's top": {
			m:     madeUp{launcher: membership.KindCC, list: "1@team-a", below: "sub"},
			wants: func(c refusedRestore) []string { return []string{c.rec.Name, c.rec.Dir} },
		},
		"a record of a team the checkout has no seat of": {
			m: madeUp{launcher: membership.KindCcy, list: "1@team-a"},
			name: func(refusedRestore) string { return otherTeam },
			wants: func(refusedRestore) []string { return []string{otherTeam, "team-b"} },
		},
	}
	for label, row := range cases {
		t.Run(label, func(t *testing.T) {
			c := refuse(t, row.m)
			if err := c.store.Write(registry.Record{
				Name: otherTeam, Dir: c.checkout, Launcher: "/usr/local/bin/ccy", Prefix: membership.KindCcy,
				Restore: true, Args: []string{"--teams", "1@team-b"},
			}); err != nil {
				t.Fatal(err)
			}
			name, from := c.rec.Name, c.checkout
			if row.name != nil {
				name = row.name(c)
			}
			if row.from != nil {
				from = row.from(t, c)
			}
			before, there := tree(t, c.checkout), tree(t, from)
			cmd, out, errOut := seatConversation(from)
			cmd.Getenv = c.where.Getenv
			if code := cmd.Run([]string{sessionFlag, name, "--set", seatConvID}); code != term.ExitFailure || out.Len() != 0 {
				t.Errorf("exit %d, stdout %q, want a refusal: %s", code, out.String(), errOut.String())
			}
			for _, want := range row.wants(c) {
				if !strings.Contains(errOut.String(), want) {
					t.Errorf("the refusal does not say %q: %s", want, errOut.String())
				}
			}
			if !maps.Equal(before, tree(t, c.checkout)) || !maps.Equal(there, tree(t, from)) {
				t.Error("something was written")
			}
		})
	}
}

// E3's and E4's usage twins, pins that pass before and after the change: the form takes no list
// beside the name, and no name without --set.
func TestSeatsBySessionNameTakeOneFormAlone(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a"})
	before := tree(t, c.checkout)
	for _, args := range [][]string{
		{"1@team-a", sessionFlag, c.rec.Name, "--set", seatConvID},
		{sessionFlag, c.rec.Name},
	} {
		cmd, out, errOut := seatConversation(c.checkout)
		cmd.Getenv = c.where.Getenv
		if code := cmd.Run(args); code == term.ExitOK || out.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q, want a refusal: %s", args, code, out.String(), errOut.String())
		}
	}
	if !maps.Equal(before, tree(t, c.checkout)) {
		t.Error("something was written")
	}
}

// E5: the refusal names the form with the session's name, once, and no seat.
func TestRestoreRefusalNamesTheSessionFormAndNoSeat(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a"})
	want := seatsCommand + sessionFlag + " " + c.rec.Name + " --set " + seatConvID
	if n := strings.Count(c.refusal, want); n != 1 {
		t.Fatalf("%q is named %d times, want once: %s", want, n, c.refusal)
	}
	if args := namedSeatsCommand(t, c.refusal); strings.Contains(strings.Join(args, " "), "@") {
		t.Errorf("the named command has a person type a seat: %q", args)
	}
}

// E5's twin: with seat records of two seats of the team, the team's name picks none, so the
// session's name is what the refusal gives.
func TestRestoreRefusalWithTwoSeatsOfATeamNamesTheSessionForm(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a", seatRecordOfAGoneConversation: true})
	const other = "2b3c4d5e-6f70-4182-93a4-b5c6d7e8f901"
	if err := conversation.RecordSeatsOf(membership.KindCcy, c.checkout, "2@team-a", other, conversation.SourceExit, 1791000000000); err != nil {
		t.Fatal(err)
	}
	_, refusal := conversation.StartPlan(c.rec, c.where)
	if refusal == nil {
		t.Fatal("StartPlan started the session, want a refusal")
	}
	c.refusal = refusal.Error()
	if want := seatsCommand + sessionFlag + " " + c.rec.Name; !strings.Contains(c.refusal, want) {
		t.Fatalf("the refusal does not name %q: %s", want, c.refusal)
	}
	c.runNamedSeatsCommand(t)
}

// runSeatsCommand runs args from the session's checkout and asserts they are accepted, that the
// session record is unchanged, and that the restore then resumes the conversation.
func (c refusedRestore) runSeatsCommand(t *testing.T, args []string) {
	t.Helper()
	c.refusal = seatsCommand + strings.Join(args, " ") + ", then "
	c.runNamedSeatsCommand(t)
}

// mustSet runs args from the session's checkout and asserts they are accepted.
func (c refusedRestore) mustSet(t *testing.T, args []string) {
	t.Helper()
	cmd, out, errOut := seatConversation(c.checkout)
	cmd.Getenv = c.where.Getenv
	if code := cmd.Run(args); code != term.ExitOK || out.String() != seatConvID+"\n" {
		t.Fatalf("%q: exit %d: %s", args, code, errOut.String())
	}
}

// tree is every regular file below dir, by its path from dir, with its bytes.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		body, err := fs.ReadFile(root, path)
		files[path] = string(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// putBack makes dir's files before again, given that they are now now.
func putBack(t *testing.T, dir string, before, now map[string]string) {
	t.Helper()
	for path := range now {
		if _, kept := before[path]; !kept {
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for path, body := range before {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
