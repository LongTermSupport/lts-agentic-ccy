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

// Plan 00053 R1 and R3: the command the restore's refusal names is accepted, leaves the session
// record as it was, and the restore then resumes that conversation.
func TestRestoreRefusalNamesACommandThatIsAccepted(t *testing.T) {
	for _, launcher := range []string{membership.KindCcy, membership.KindCC} {
		t.Run(launcher, func(t *testing.T) { namedCommandCase(t, launcher) })
	}
}

// namedCommandCase is one made-up seated session of launcher whose teams are on teamchat, with no
// seat record, and its conversation recorded under its own name on the agent bus.
func namedCommandCase(t *testing.T, launcher string) {
	t.Helper()
	home, checkout, state := t.TempDir(), gitCheckout(t), t.TempDir()
	where := conversation.Where{ClaudeHome: filepath.Join(home, ".claude"), Getenv: func(k string) string {
		switch k {
		case "HOME":
			return home
		case "CCY_STATE_DIR":
			return state
		}
		return ""
	}}
	poolTeamchatSeat(t, home, checkout, "team-a")
	rec := registry.Record{
		Name: launcher + "-team-a-proj-1", Dir: checkout, Launcher: "/usr/local/bin/" + launcher, Prefix: launcher,
		Restore: true, Args: []string{"--teams", "1@team-a"},
	}
	store, err := registry.Locate(where.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(rec); err != nil {
		t.Fatal(err)
	}
	before, err := store.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	plantOwnAgentBusConversation(t, where, rec)

	_, refusal := conversation.StartPlan(rec, where)
	if refusal == nil {
		t.Fatal("StartPlan started the session, want a refusal")
	}
	args := namedSeatsCommand(t, refusal.Error())

	c, out, errOut := seatConversation(checkout)
	c.Getenv = where.Getenv
	if code := c.Run(args); code != term.ExitOK || out.String() != seatConvID+"\n" {
		t.Fatalf("the named command %q was not accepted: exit %d: %s\nthe refusal: %v", args, code, errOut.String(), refusal)
	}
	after, err := store.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Records, after.Records) || len(after.Problems) != 0 {
		t.Fatalf("the session record changed: %+v, was %+v", after, before)
	}
	got, err := conversation.StartPlan(rec, where)
	if err != nil || got.Fresh || got.ID != seatConvID {
		t.Fatalf("after the named command: StartPlan = %+v, %v; want %s resumed", got, err, seatConvID)
	}
}

// namedSeatsCommand is the arguments of the `ccy-teams seats conversation` command text names.
func namedSeatsCommand(t *testing.T, text string) []string {
	t.Helper()
	_, rest, found := strings.Cut(text, "ccy-teams seats conversation ")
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

// plantOwnAgentBusConversation records seatConvID under rec's own name on the agent bus, with its
// transcript where rec's launcher keeps it.
func plantOwnAgentBusConversation(t *testing.T, where conversation.Where, rec registry.Record) {
	t.Helper()
	dir, err := transcript.Dir(rec.Prefix, rec.Dir, where.ClaudeHome)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(membership.SessionDir(rec.Dir, rec.Name), conversation.File)
	files := map[string]string{
		record: `{"v":1,"session":"` + rec.Name + `","session_id":"` + seatConvID +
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
