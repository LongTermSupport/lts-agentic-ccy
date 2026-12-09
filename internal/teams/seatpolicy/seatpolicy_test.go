package seatpolicy_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/seatpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const policyText = "team\tt1\n" +
	"floor\tcoordinator\topus-5.5 high\tdeclared\tsonnet low\n" +
	"floor\tworker\tsonnet-5.5 medium\tdefault\t-\n" +
	"floor\treviewer\t-\tnone\t-\n" +
	"floor\tcollaborator\t-\tnone\t-\n" +
	"floor\tdeployer\topus-5.5 medium\tdefault\t-\n" +
	"deployers\t0\n" +
	"authorisers\t-\n" +
	"allow\t-\n" +
	"seat\tboss.1\tcoordinator\tenrolled\n" +
	"seat\twork.2\tworker\tenrolled\n" +
	"seat\twork.3\tworker\tenrolled\n"

const noPolicyText = "team\tt2\n" +
	"floor\tcoordinator\t-\tnone\t-\n" +
	"floor\tworker\t-\tnone\t-\n" +
	"floor\treviewer\t-\tnone\t-\n" +
	"floor\tcollaborator\t-\tnone\t-\n" +
	"floor\tdeployer\topus-5.5 medium\tdefault\t-\n" +
	"deployers\t0\n" +
	"authorisers\t-\n" +
	"allow\t-\n" +
	"seat\tboss.1\tcoordinator\tenrolled\n" +
	"seat\twork.2\tworker\tenrolled\n"

func team(t *testing.T, text string) seatpolicy.Team {
	t.Helper()
	tm, err := seatpolicy.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func TestParse(t *testing.T) {
	t.Parallel()
	tm := team(t, policyText)
	if got := tm.Floors["worker"]; got != (seatpolicy.Floor{Model: "sonnet-5.5", Effort: "medium"}) {
		t.Fatalf("worker floor = %v", got)
	}
	if _, has := tm.Floors["reviewer"]; has {
		t.Fatal("a role with no floor must have none")
	}
	if tm.Roles["boss.1"] != "coordinator" || tm.Roles["work.2"] != "worker" {
		t.Fatalf("roles = %v", tm.Roles)
	}
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"empty":           "",
		"floor one field": "floor\tworker\topus-5.5\tdeclared\t-\n",
		"short seat":      "seat\tboss.1\n",
	} {
		if _, err := seatpolicy.Parse([]byte(text)); err == nil {
			t.Errorf("%s: Parse accepted %q", name, text)
		}
	}
}

func seat(h string) seatpolicy.Seat { return seatpolicy.Seat{Team: "t1", Handle: h} }

func TestResolve(t *testing.T) {
	t.Parallel()
	teams := map[string]seatpolicy.Team{"t1": team(t, policyText), "t2": team(t, noPolicyText)}
	declared := map[string]map[string]seatpolicy.Declared{
		"t1": {"work.3": {Model: "claude-opus-5-5", Effort: "high"}},
	}
	cases := map[string]struct {
		seats []seatpolicy.Seat
		want  launchpolicy.Policy
	}{
		"no policy, no models": {[]seatpolicy.Seat{{Team: "t2", Handle: "work.2"}}, launchpolicy.Policy{}},
		"worker floor":         {[]seatpolicy.Seat{seat("work.2")}, launchpolicy.Policy{Role: "worker", Floor: "sonnet-5.5", FloorEffort: "medium"}},
		"coordinator floor":    {[]seatpolicy.Seat{seat("boss.1")}, launchpolicy.Policy{Role: "coordinator", Floor: "opus-5.5", FloorEffort: "high"}},
		"floor and model":      {[]seatpolicy.Seat{seat("work.3")}, launchpolicy.Policy{Role: "worker", Floor: "sonnet-5.5", FloorEffort: "medium", Model: "claude-opus-5-5", Effort: "high"}},
		"same floor twice":     {[]seatpolicy.Seat{seat("work.2"), {Team: "t1", Handle: "work.2"}}, launchpolicy.Policy{Role: "worker", Floor: "sonnet-5.5", FloorEffort: "medium"}},
		"no seats":             {nil, launchpolicy.Policy{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := seatpolicy.Resolve(c.seats, teams, declared)
			if err != nil || got != c.want {
				t.Fatalf("Resolve = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

func TestResolveModelOnly(t *testing.T) {
	t.Parallel()
	teams := map[string]seatpolicy.Team{"t2": team(t, noPolicyText)}
	declared := map[string]map[string]seatpolicy.Declared{"t2": {"work.2": {Model: "claude-sonnet-5-5", Effort: "low"}}}
	got, err := seatpolicy.Resolve([]seatpolicy.Seat{{Team: "t2", Handle: "work.2"}}, teams, declared)
	want := launchpolicy.Policy{Model: "claude-sonnet-5-5", Effort: "low"}
	if err != nil || got != want {
		t.Fatalf("Resolve = %v, %v; want %v", got, err, want)
	}
}

func TestResolveRefusesSeatsOfDifferentFloors(t *testing.T) {
	t.Parallel()
	teams := map[string]seatpolicy.Team{"t1": team(t, policyText)}
	_, err := seatpolicy.Resolve([]seatpolicy.Seat{seat("boss.1"), seat("work.2")}, teams, nil)
	if !errors.Is(err, seatpolicy.ErrMixed) {
		t.Fatalf("err = %v, want ErrMixed", err)
	}
	for _, name := range []string{"boss.1", "work.2", "coordinator", "worker"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the refusal %q must name %s", err, name)
		}
	}
}

func TestResolveRefusesAnUnknownSeat(t *testing.T) {
	t.Parallel()
	teams := map[string]seatpolicy.Team{"t1": team(t, policyText)}
	if _, err := seatpolicy.Resolve([]seatpolicy.Seat{seat("ghost.9")}, teams, nil); err == nil {
		t.Fatal("a seat not on the team's roster must be refused")
	}
	if _, err := seatpolicy.Resolve([]seatpolicy.Seat{{Team: "nope", Handle: "x"}}, teams, nil); err == nil {
		t.Fatal("a team with no policy read must be refused")
	}
}

type fakeRunner struct {
	cmd execx.Cmd
	res execx.Result
	err error
}

func (f *fakeRunner) Run(_ context.Context, c execx.Cmd) (execx.Result, error) {
	f.cmd = c
	return f.res, f.err
}

func TestAdminRunsTeamPolicy(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{res: execx.Result{Stdout: []byte(policyText)}}
	tm, err := seatpolicy.Admin{Runner: r, Binary: "/bin/admin"}.Team(context.Background(), "t1")
	if err != nil || tm.Roles["boss.1"] != "coordinator" {
		t.Fatalf("Team = %v, %v", tm, err)
	}
	if r.cmd.Name != "/bin/admin" || strings.Join(r.cmd.Args, " ") != "team policy --team t1" {
		t.Fatalf("ran %v", r.cmd)
	}
}

func TestAdminReportsItsStderr(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{res: execx.Result{Stderr: []byte("no such team")}, err: errors.New("exit 1")}
	_, err := seatpolicy.Admin{Runner: r, Binary: "/bin/admin"}.Team(context.Background(), "t1")
	if err == nil || !strings.Contains(err.Error(), "no such team") {
		t.Fatalf("err = %v, want the verb's stderr", err)
	}
}
