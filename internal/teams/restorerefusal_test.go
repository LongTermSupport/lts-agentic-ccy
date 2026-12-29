package teams

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

// The commands a restore's refusal can name.
const (
	seatsCommand  = "ccy-teams seats conversation "
	retireCommand = "ccy-sessions " + conversation.RetireVerb + " "
)

// refusedRestore is one made-up seated session the restore refuses: its teams are on teamchat, it
// has no seat record, and a conversation of its checkout is recorded on the agent bus.
type refusedRestore struct {
	rec      registry.Record
	checkout string
	where    conversation.Where
	store    *registry.Store
	refusal  string
}

// madeUp is what a case varies: the launcher, the --teams list, the directory below the
// checkout's top the session ran in ("" for the top), the session name the conversation is
// recorded under ("" for the session's own) and the record's fresh mark.
type madeUp struct {
	launcher, list, below, recordedAs string
	marked                            bool
	// seatRecordOfAGoneConversation gives the list's seat a record whose transcript is not there.
	seatRecordOfAGoneConversation bool
}

// Plan 00053 R1 and R3: the command the restore's refusal names is accepted, leaves the session
// record as it was, and the restore then resumes that conversation.
func TestRestoreRefusalNamesACommandThatIsAccepted(t *testing.T) {
	for _, launcher := range []string{membership.KindCcy, membership.KindCC} {
		t.Run(launcher, func(t *testing.T) {
			c := refuse(t, madeUp{launcher: launcher, list: "1@team-a"})
			c.runNamedSeatsCommand(t)
		})
	}
}

// R2: the refusal names the seats command once and no other command.
func TestRestoreRefusalNamesOneCommandAlone(t *testing.T) {
	for _, marked := range []bool{true, false} {
		c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a", marked: marked})
		if n := strings.Count(c.refusal, seatsCommand); n != 1 {
			t.Errorf("marked %v: the seats command is named %d times, want once: %s", marked, n, c.refusal)
		}
		for _, other := range []string{retireCommand, "ccy-sessions declare", "--resume"} {
			if strings.Contains(c.refusal, other) {
				t.Errorf("marked %v: the refusal also names %q: %s", marked, other, c.refusal)
			}
		}
	}
}

// R3's strict twin: with a list naming a seat the pool does not hold, the refusal names a command
// that is accepted, or none and says what is missing.
func TestRestoreRefusalNamesNoCommandThatWouldBeRefused(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "9@team-a"})
	c.mustNotNameRetiringItsOwnName(t)
	if strings.Contains(c.refusal, seatsCommand) {
		c.runNamedSeatsCommand(t)
		return
	}
	if !saysWhatIsMissing(c.refusal, c.rec.Name, "9@team-a") {
		t.Errorf("the refusal names no command and does not say what is missing: %s", c.refusal)
	}
}

// R5 and R7: where no seats command can be given, the refusal names none and says what is
// missing, naming the record.
func TestRestoreRefusalWithNoCommandSaysWhatIsMissing(t *testing.T) {
	cases := map[string]struct {
		m       madeUp
		missing func(c refusedRestore) string
	}{
		"a list naming a team alone": {
			madeUp{launcher: membership.KindCcy, list: "team-a"},
			func(refusedRestore) string { return "team-a" },
		},
		"a cc session below the checkout's top": {
			madeUp{launcher: membership.KindCC, list: "1@team-a", below: "sub"},
			func(c refusedRestore) string { return c.rec.Dir },
		},
	}
	for name, row := range cases {
		t.Run(name, func(t *testing.T) {
			c := refuse(t, row.m)
			c.mustNotNameRetiringItsOwnName(t)
			if strings.Contains(c.refusal, seatsCommand) {
				t.Errorf("the refusal names a seats command that would be refused: %s", c.refusal)
			}
			if !saysWhatIsMissing(c.refusal, c.rec.Name, row.missing(c)) {
				t.Errorf("the refusal does not say what is missing: %s", c.refusal)
			}
		})
	}
}

// The strict twin of the check above: a text with no command and no reason does not pass it.
func TestSaysWhatIsMissingNeedsAReason(t *testing.T) {
	const lead = "  No command resumes it as ccy-a's: "
	for text, want := range map[string]bool{
		"ccy-a: refused":                     false,
		"ccy-a: refused\n" + lead:            false,
		"ccy-a: refused team-a\n" + lead:     false,
		"ccy-a: refused\n" + lead + "team-a": true,
	} {
		if got := saysWhatIsMissing(text, "ccy-a", "team-a"); got != want {
			t.Errorf("saysWhatIsMissing(%q) = %v, want %v", text, got, want)
		}
	}
}

// saysWhatIsMissing is whether text has the line saying no command resumes name's session, with a
// reason on that line that names missing.
func saysWhatIsMissing(text, name, missing string) bool {
	_, rest, found := strings.Cut(text, "  No command resumes it as "+name+"'s: ")
	reason, _, _ := strings.Cut(rest, "\n")
	return found && strings.Contains(reason, missing)
}

// mustNotNameRetiringItsOwnName fails if the refusal names retiring the session's own name, which
// is refused while the session has a record.
func (c refusedRestore) mustNotNameRetiringItsOwnName(t *testing.T) {
	t.Helper()
	if strings.Contains(c.refusal, retireCommand+c.checkout+" "+c.rec.Name) {
		t.Errorf("the refusal names retiring the session's own name, which its record refuses: %s", c.refusal)
	}
}

// R8: the command named for a conversation under another session's name is accepted too.
func TestRestoreRefusalOverAnotherNameNamesACommandThatIsAccepted(t *testing.T) {
	for _, launcher := range []string{membership.KindCcy, membership.KindCC} {
		t.Run(launcher, func(t *testing.T) {
			c := refuse(t, madeUp{launcher: launcher, list: "1@team-a", recordedAs: launcher + "-proj"})
			c.runNamedSeatsCommand(t)
		})
	}
}

// R8's twin, a pin that passes before and after the change: with a seat record of the team, the
// command named takes the team's name, and is accepted.
func TestRestoreRefusalOverAnotherNameWithASeatRecordNamesTheTeam(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a", recordedAs: "ccy-proj", seatRecordOfAGoneConversation: true})
	if !strings.Contains(c.refusal, seatsCommand+"team-a --set "+seatConvID) {
		t.Fatalf("the refusal does not name the command by the team: %s", c.refusal)
	}
	c.runNamedSeatsCommand(t)
}

// Pin R4, passing before and after the change: the other record's name, id and retire command are
// named (the seats argument is not pinned here).
func TestRestoreRefusalOverAnotherNameStillNamesIt(t *testing.T) {
	c := refuse(t, madeUp{launcher: membership.KindCcy, list: "1@team-a", recordedAs: "ccy-proj"})
	for _, want := range []string{"ccy-proj: conversation " + seatConvID, retireCommand + c.checkout + " ccy-proj"} {
		if !strings.Contains(c.refusal, want) {
			t.Errorf("the refusal does not say %q: %s", want, c.refusal)
		}
	}
}

// refuse builds m and takes the restore's refusal of it.
func refuse(t *testing.T, m madeUp) refusedRestore {
	t.Helper()
	home, checkout, state := t.TempDir(), gitCheckout(t), t.TempDir()
	c := refusedRestore{checkout: checkout, where: conversation.Where{
		ClaudeHome: filepath.Join(home, ".claude"), Getenv: func(k string) string {
			switch k {
			case "HOME":
				return home
			case "CCY_STATE_DIR":
				return state
			}
			return ""
		},
	}}
	poolTeamchatSeat(t, home, checkout, "team-a")
	c.rec = registry.Record{
		Name: m.launcher + "-team-a-proj-1", Dir: filepath.Join(checkout, m.below),
		Launcher: "/usr/local/bin/" + m.launcher, Prefix: m.launcher,
		Restore: true, FreshIfNoConversation: m.marked, Args: []string{"--teams", m.list},
	}
	if err := os.MkdirAll(c.rec.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := registry.Locate(c.where.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	c.store = store
	if err := store.Write(c.rec); err != nil {
		t.Fatal(err)
	}
	recordedAs := m.recordedAs
	if recordedAs == "" {
		recordedAs = c.rec.Name
	}
	c.plantAgentBusConversation(t, recordedAs)
	if m.seatRecordOfAGoneConversation {
		const gone = "1a2b3c4d-5e6f-4071-8293-a4b5c6d7e8f9"
		if err := conversation.RecordSeatsOf(m.launcher, checkout, m.list, gone, conversation.SourceExit, 1791000000000); err != nil {
			t.Fatal(err)
		}
	}
	got, refusal := conversation.StartPlan(c.rec, c.where)
	if refusal == nil {
		t.Fatalf("StartPlan started the session (%+v), want a refusal", got)
	}
	c.refusal = refusal.Error()
	return c
}

// runNamedSeatsCommand runs the seats command the refusal names and asserts that it is accepted,
// that the session record is unchanged, and that the restore then resumes the conversation.
func (c refusedRestore) runNamedSeatsCommand(t *testing.T) {
	t.Helper()
	before, err := c.store.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	args := namedSeatsCommand(t, c.refusal)
	cmd, out, errOut := seatConversation(c.checkout)
	cmd.Getenv = c.where.Getenv
	if code := cmd.Run(args); code != term.ExitOK || out.String() != seatConvID+"\n" {
		t.Fatalf("the named command %q was not accepted: exit %d: %s\nthe refusal: %s", args, code, errOut.String(), c.refusal)
	}
	after, err := c.store.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Records, after.Records) || len(after.Problems) != 0 {
		t.Fatalf("the session record changed: %+v, was %+v", after, before)
	}
	got, err := conversation.StartPlan(c.rec, c.where)
	if err != nil || got.Fresh || got.ID != seatConvID {
		t.Fatalf("after the named command: StartPlan = %+v, %v; want %s resumed", got, err, seatConvID)
	}
}

// namedSeatsCommand is the arguments of the seats command text names.
func namedSeatsCommand(t *testing.T, text string) []string {
	t.Helper()
	_, rest, found := strings.Cut(text, seatsCommand)
	if !found {
		t.Fatalf("the refusal names no seats conversation command: %s", text)
	}
	command, _, found := strings.Cut(rest, ", then ")
	if !found {
		t.Fatalf("the named command does not end where the restore follows it: %s", text)
	}
	return strings.Fields(command)
}

// poolTeamchatSeat puts a seat of team in checkout's pool under home, which makes the team
// teamchat's there.
func poolTeamchatSeat(t *testing.T, home, checkout, team string) {
	t.Helper()
	store, err := paths.SeatStore(filepath.Join(home, ".local/state"))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(resolved)
	if err != nil {
		t.Fatal(err)
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store.PoolTeam(key, id), "repo.1+site.host"), 0o700); err != nil {
		t.Fatal(err)
	}
}

// plantAgentBusConversation records seatConvID under session on the agent bus, with its
// transcript where the case's launcher keeps it.
func (c refusedRestore) plantAgentBusConversation(t *testing.T, session string) {
	t.Helper()
	dir, err := transcript.Dir(c.rec.Prefix, c.rec.Dir, c.where.ClaudeHome)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(membership.SessionDir(c.checkout, session), conversation.File)
	files := map[string]string{
		record: `{"v":1,"session":"` + session + `","session_id":"` + seatConvID +
			`","source":"startup","written_ms":1791000000000}`,
		filepath.Join(dir, seatConvID+".jsonl"): "{}\n",
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
