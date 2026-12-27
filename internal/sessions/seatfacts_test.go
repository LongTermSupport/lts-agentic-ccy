package sessions

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

const factsHostVars = "teamchat_address: 192.0.2.10\nteamchat_teams:\n  - team: alpha\n    state: present\n    port: 8460\n" +
	"    description: \"An example team\"\n    networks: []\n    humans: [alice]\n" +
	"    trust:\n      kind: github\n      org: example-org\n    nicknames:\n      \"" + seatA + "\": Scribe\n"

// factsWorld is a host with a declaration and alpha's status record under its own roots.
type factsWorld struct {
	env    map[string]string
	record string
}

func newFactsWorld(t *testing.T) factsWorld {
	t.Helper()
	return newFactsWorldOf(t, status.Member{Handle: seatA, Kind: "agent", Role: "coordinator", State: "enrolled", Rooms: map[string]string{}})
}

// newFactsWorldOf is newFactsWorld with the given rows in alpha's record.
func newFactsWorldOf(t *testing.T, members ...status.Member) factsWorld {
	t.Helper()
	dir := t.TempDir()
	hostVars := filepath.Join(dir, "localhost.yml")
	if err := os.WriteFile(hostVars, []byte(factsHostVars), 0o600); err != nil {
		t.Fatal(err)
	}
	alpha, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	record := status.Next(nil, alpha, time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	record.Name, record.Origin = "Alpha", status.OriginV2
	record.Homeserver = status.Homeserver{Unit: "active", Probe: status.ProbeOK}
	record.Backup = status.Backup{LastRun: status.RunNone}
	record.Members = members
	file := dir + paths.StatusFile(alpha)
	if err = os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err = status.Write(file, record, -1); err != nil {
		t.Fatal(err)
	}
	return factsWorld{env: map[string]string{"CCY_TEAMS_HOST_VARS": hostVars, "CCY_TEAMS_TEAMCHAT_ROOT": dir}, record: file}
}

func factsOver(env map[string]string, readFile func(string) ([]byte, error)) SeatFacts {
	return hostSeatFacts(func(k string) string { return env[k] }, readFile)
}

func TestASeatsNicknameComesFromTheDeclarationAndItsRoleFromTheStatusRecord(t *testing.T) {
	got, err := factsOver(newFactsWorld(t).env, os.ReadFile).Of("alpha", seatA)
	if err != nil || got != (SeatFact{Nickname: "Scribe", Role: "coordinator"}) {
		t.Fatalf("%+v %v", got, err)
	}
}

// A desktop that runs no team has no checkout recorded and no status record: nothing to say,
// and nothing wrong.
func TestAHostWithNoDeclarationAndNoRecordSaysNothingAndIsNoError(t *testing.T) {
	env := map[string]string{"CCY_TEAMS_TEAMCHAT_ROOT": t.TempDir()}
	absent := func(string) ([]byte, error) { return nil, fs.ErrNotExist }
	nothing := SeatFact{Why: noRecord}
	got, err := factsOver(env, absent).Of("alpha", seatA)
	if err != nil || got != nothing {
		t.Fatalf("%+v %v", got, err)
	}
	env["CCY_TEAMS_HOST_VARS"] = filepath.Join(t.TempDir(), "not-there.yml")
	if got, err = factsOver(env, absent).Of("alpha", seatA); err != nil || got != nothing {
		t.Fatalf("an absent host_vars: %+v %v", got, err)
	}
}

func TestAnUnreadableRecordStillAnswersWithWhatTheOtherSays(t *testing.T) {
	world := newFactsWorld(t)
	if err := os.WriteFile(world.record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := factsOver(world.env, os.ReadFile).Of("alpha", seatA)
	why := got.Why
	got.Why = ""
	if err == nil || !strings.Contains(err.Error(), world.record) || got != (SeatFact{Nickname: "Scribe"}) ||
		!strings.HasPrefix(why, "team record unreadable: ") {
		t.Fatalf("%+v %v", got, err)
	}
}
