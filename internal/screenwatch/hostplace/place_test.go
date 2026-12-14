package hostplace_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch/hostplace"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// seatsFake is a v2 session's seats: only what the placer reads. The rest of the interface is the
// embedded nil, which would panic if the placer reached for it.
type seatsFake struct {
	hot.TeamchatSeats
	desired   state.Desired
	handle    string
	handleErr error
}

func (f seatsFake) Desired() state.Desired { return f.desired }

func (f seatsFake) Handle(context.Context, string) (string, error) { return f.handle, f.handleErr }

func desiredIn(t *testing.T, teams ...string) state.Desired {
	t.Helper()
	var d state.Desired
	for _, team := range teams {
		id, err := paths.ParseTeamID(team)
		if err != nil {
			t.Fatal(err)
		}
		d.Seats = append(d.Seats, state.DesiredSeat{Team: id, Seat: "1"})
	}
	return d
}

func placer(rec *registry.Record, run hot.Running, runErr error) hostplace.Placer {
	return hostplace.Placer{
		Record: func(string) (registry.Record, bool, error) {
			if rec == nil {
				return registry.Record{}, false, nil
			}
			return *rec, true, nil
		},
		Running: func(registry.Record) (hot.Running, error) { return run, runErr },
	}
}

func TestATeamchatSessionIsPlacedOnEachOfItsTeamsWithItsSeatHandle(t *testing.T) {
	rec := &registry.Record{Name: "ccy-a"}
	run := hot.Running{Bus: hot.BusV2, V2: seatsFake{desired: desiredIn(t, "alpha", "beta", "alpha"), handle: "proj.1+local.podman"}}
	got, err := placer(rec, run, nil).Place(context.Background(), "ccy-a")
	if err != nil || len(got) != 2 || got[0].Team != "alpha" || got[1].Team != "beta" || got[0].Handle != "proj.1+local.podman" {
		t.Fatalf("got %+v, err %v, want alpha then beta, each once", got, err)
	}
}

func TestASessionWithNoRecordOrNoTeamchatSeatIsOnNoTeam(t *testing.T) {
	for name, tc := range map[string]struct {
		rec *registry.Record
		run hot.Running
	}{
		"no record":   {nil, hot.Running{}},
		"no bus":      {&registry.Record{Name: "ccy-a"}, hot.Running{Bus: hot.BusNone}},
		"agent bus":   {&registry.Record{Name: "ccy-a"}, hot.Running{Bus: hot.BusV1}},
		"no v2 seats": {&registry.Record{Name: "ccy-a"}, hot.Running{Bus: hot.BusV2, V2: seatsFake{}}},
	} {
		if got, err := placer(tc.rec, tc.run, nil).Place(context.Background(), "ccy-a"); err != nil || len(got) != 0 {
			t.Errorf("%s: got %+v, err %v, want no team", name, got, err)
		}
	}
}

func TestAMembershipThatCannotBeReadOrAHandleThatCannotBeFoundIsAnError(t *testing.T) {
	rec := &registry.Record{Name: "ccy-a"}
	if _, err := placer(rec, hot.Running{}, errors.New("membership unreadable")).Place(context.Background(), "ccy-a"); err == nil || !strings.Contains(err.Error(), "membership unreadable") {
		t.Fatalf("err %v", err)
	}
	run := hot.Running{Bus: hot.BusV2, V2: seatsFake{desired: desiredIn(t, "alpha"), handleErr: errors.New("seat store down")}}
	if _, err := placer(rec, run, nil).Place(context.Background(), "ccy-a"); err == nil || !strings.Contains(err.Error(), "seat store down") {
		t.Fatalf("err %v", err)
	}
}

func TestARecordThatCannotBeReadIsAnError(t *testing.T) {
	p := hostplace.Placer{Record: func(string) (registry.Record, bool, error) {
		return registry.Record{}, false, errors.New("registry unreadable")
	}}
	if _, err := p.Place(context.Background(), "ccy-a"); err == nil {
		t.Fatal("a record that could not be read was taken as no team")
	}
}
