package teamchatlaunch

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// withDuty gives the launch's one seat the duty d in its team's status record.
func withDuty(w launchWorld, d duty.Duty) {
	w.launch.Status = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{Members: []status.Member{{Handle: "repo.1+site.podman", State: "enrolled", Duty: &d}}}, true, nil
	}
}

// A seat the team declares as its liaison starts a launch the seat wall judges: the run
// arguments carry its label, so the one step every launch passes through makes the checkout
// read-only and removes the write credentials (issue 203).
func TestALiaisonSeatsLaunchCarriesTheWallsLabel(t *testing.T) {
	w := newLaunchWorld(t)
	withDuty(w, duty.Liaison)
	taken, err := w.launch.Take(context.Background(), mustSession(t, "s1"), "1@alpha", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if !seatwall.IsLiaison(taken.Args) {
		t.Fatalf("a liaison seat's launch has no wall label: %q", taken.Args)
	}
}

func TestOtherDutiesCarryNoLabel(t *testing.T) {
	for _, d := range []duty.Duty{duty.Worker, duty.Coordinator, duty.Host, ""} {
		w := newLaunchWorld(t)
		withDuty(w, d)
		taken, err := w.launch.Take(context.Background(), mustSession(t, "s1"), "1@alpha", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if seatwall.IsLiaison(taken.Args) || slices.Contains(taken.Args, seatwall.Label) {
			t.Errorf("duty %q is walled: %q", d, taken.Args)
		}
	}
}
