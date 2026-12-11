package teams

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/seatcheckouts"
)

func newStore(t *testing.T) *registry.Store {
	t.Helper()
	return registry.New(filepath.Join(t.TempDir(), "ccy", "sessions"))
}

func noRegistry() (*registry.Store, error) { return nil, errors.New("no registry") }

// A record whose --teams cannot be read is named in the error, never skipped: it may be in the team.
func TestARecordWhoseTeamsCannotBeReadIsAnErrorNamingIt(t *testing.T) {
	store := newStore(t)
	dir := t.TempDir()
	writeRecords(t, store, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/x/ccy", Prefix: "ccy", Args: []string{"--teams", "not-a-seat"}})
	notBus := func(registry.Record) (bool, error) { return true, nil }

	if _, err := stoppedOn(store, "alpha", notBus); err == nil || !strings.Contains(err.Error(), "ccy-a") {
		t.Errorf("stoppedOn: %v", err)
	}
	if err := takeStoppedOff(store, "alpha", []string{"ccy-a"}); err == nil || !strings.Contains(err.Error(), "ccy-a") {
		t.Errorf("takeStoppedOff: %v", err)
	}
}

func TestAnUnreadableSessionRecordStopsTheStoppedSessionSearch(t *testing.T) {
	store := newStore(t)
	writeRecords(t, store, registry.Record{Name: "ccy-a", Dir: t.TempDir(), Launcher: "/x/ccy", Prefix: "ccy"})
	if err := store.PutRaw("ccy-broken", []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if _, err := stoppedOn(store, "alpha", func(registry.Record) (bool, error) { return true, nil }); err == nil ||
		!strings.Contains(err.Error(), "could not be read") {
		t.Errorf("an unreadable record: %v", err)
	}
}

// A registry directory that cannot be listed is an error, never an empty team.
func TestAStoppedSessionSearchStopsWhenTheRegistryCannotBeListed(t *testing.T) {
	notADirectory := filepath.Join(t.TempDir(), "sessions")
	if err := os.WriteFile(notADirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := stoppedOn(registry.New(notADirectory), "alpha", func(registry.Record) (bool, error) { return true, nil }); err == nil {
		t.Error("a registry that is a file was read as empty")
	}
}

func TestATeamsSessionsAreNotSearchedInARegistryThatCannotBeOpened(t *testing.T) {
	if _, err := stoppedOnBus(noRegistry, func(string) string { return "" }, "alpha"); err == nil || err.Error() != "no registry" {
		t.Errorf("stoppedOnBus: %v", err)
	}
	if err := takeStoppedOffIn(noRegistry, "alpha", []string{"ccy-a"}); err == nil || err.Error() != "no registry" {
		t.Errorf("takeStoppedOffIn: %v", err)
	}
}

func TestForgetTeamStopsWhenTheCheckoutsHoldingSeatsCannotBeListed(t *testing.T) {
	store := newStore(t)
	path := seatcheckouts.Of(store).Path()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("relative/path\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := forgetTeam(func() (*registry.Store, error) { return store, nil }, "alpha"); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("forgetTeam: %v", err)
	}
}

// Taking a team off a stopped session is refused, not half done, when the session's record is
// gone or its checkout cannot be opened, or its keeper report cannot be removed.
func TestTakingASessionOffATeamNamesWhatStopsIt(t *testing.T) {
	store := newStore(t)
	gone := filepath.Join(t.TempDir(), "gone")
	blocked := t.TempDir()
	writeRecords(t, store,
		registry.Record{Name: "ccy-gone", Dir: gone, Launcher: "/x/ccy", Prefix: "ccy", Args: []string{"--teams", "1@alpha"}},
		registry.Record{Name: "ccy-blocked", Dir: blocked, Launcher: "/x/ccy", Prefix: "ccy", Args: []string{"--teams", "1@alpha"}},
	)
	// A non-empty directory where the keeper report should be is not removable as a file.
	report := membership.ReportPath(blocked, "ccy-blocked")
	if err := os.MkdirAll(filepath.Join(report, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"no-such-record": "no-such-record",
		"ccy-gone":       "could not open session ccy-gone's checkout",
		"ccy-blocked":    "could not remove session ccy-blocked's keeper report",
	} {
		if err := takeStoppedOff(store, "alpha", []string{name}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want it to say %q", name, err, want)
		}
	}
}
