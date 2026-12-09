// Package seatpolicy works out a launch's seat policy (issue 158, the launcher's half of
// teamchat's team policy): the role and floor teamchat's `run` holds a session to, from
// `teamchat-admin team policy`, and the model and effort the team declares for each seat. A
// session has one policy, so seats of different roles or floors are refused, naming them.
package seatpolicy

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The refusals: a policy answer that cannot be read, a seat the policy does not know, and a
// session whose seats do not share one policy.
var (
	ErrAnswer  = errors.New("the team policy answer is not usable")
	ErrUnknown = errors.New("the team policy does not know the seat")
	ErrMixed   = errors.New("the session's seats do not share one policy")
)

// Floor is a role's floor as teamchat spells it: a model such as opus-5.5 and an effort.
type Floor struct{ Model, Effort string }

// Team is one team's effective policy: the floor of each role that has one, and each seat's role.
type Team struct {
	Floors map[string]Floor
	Roles  map[string]string
}

// Declared is the model and effort a team declares for a seat, as the declaration spells them.
type Declared struct{ Model, Effort string }

// Seat is one seat of a launch by its team and handle.
type Seat struct{ Team, Handle string }

// Parse reads the answer of `teamchat-admin team policy`: tab-separated floor and seat lines.
func Parse(out []byte) (Team, error) {
	t := Team{Floors: map[string]Floor{}, Roles: map[string]string{}}
	seen := false
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "team":
			seen = true
		case "floor":
			if len(f) < 4 {
				return Team{}, fmt.Errorf("%w: the floor line %q has too few fields", ErrAnswer, line)
			}
			if f[3] == "none" {
				continue
			}
			model, effort, ok := strings.Cut(f[2], " ")
			if !ok {
				return Team{}, fmt.Errorf("%w: the floor line %q names no model and effort", ErrAnswer, line)
			}
			t.Floors[f[1]] = Floor{Model: model, Effort: effort}
		case "seat":
			if len(f) < 3 {
				return Team{}, fmt.Errorf("%w: the seat line %q has too few fields", ErrAnswer, line)
			}
			t.Roles[f[1]] = f[2]
		}
	}
	if !seen {
		return Team{}, fmt.Errorf("%w: it has no team line", ErrAnswer)
	}
	return t, nil
}

// Admin reads a team's policy from teamchat-admin through Runner.
type Admin struct {
	Runner execx.Runner
	Binary string
}

// Team is `teamchat-admin team policy --team team`, parsed.
func (a Admin) Team(ctx context.Context, team string) (Team, error) {
	argv := []string{"team", "policy", "--team", team}
	res, err := a.Runner.Run(ctx, execx.Cmd{Name: a.Binary, Args: argv})
	if err != nil {
		return Team{}, fmt.Errorf("%s %s failed (%w): %s", a.Binary, strings.Join(argv, " "), err, strings.TrimSpace(string(res.Stderr)))
	}
	return Parse(res.Stdout)
}

// one is a seat's own policy.
func one(s Seat, teams map[string]Team, models map[string]map[string]Declared) (launchpolicy.Policy, string, error) {
	t, ok := teams[s.Team]
	if !ok {
		return launchpolicy.Policy{}, "", fmt.Errorf("%w: no policy was read for team %s", ErrUnknown, s.Team)
	}
	role, ok := t.Roles[s.Handle]
	if !ok {
		return launchpolicy.Policy{}, "", fmt.Errorf("%w: %s is not on team %s's roster", ErrUnknown, s.Handle, s.Team)
	}
	var p launchpolicy.Policy
	if f, has := t.Floors[role]; has {
		p = launchpolicy.Policy{Role: role, Floor: f.Model, FloorEffort: f.Effort}
	}
	if d, has := models[s.Team][s.Handle]; has {
		p.Model, p.Effort = d.Model, d.Effort
	}
	return p, role, p.Check()
}

// Resolve is the one policy of seats' session. No seat having a floor or a model is the zero
// policy, and a launch with it is the launch of a team with no policy. Seats whose policies
// differ are refused, each named with its role and floor.
func Resolve(seats []Seat, teams map[string]Team, models map[string]map[string]Declared) (launchpolicy.Policy, error) {
	var first launchpolicy.Policy
	byPolicy := map[launchpolicy.Policy][]string{}
	for i, s := range seats {
		p, role, err := one(s, teams, models)
		if err != nil {
			return launchpolicy.Policy{}, err
		}
		if i == 0 {
			first = p
		}
		byPolicy[p] = append(byPolicy[p], s.Team+"/"+s.Handle+" ("+role+", "+describe(p)+")")
	}
	if len(byPolicy) > 1 {
		var parts []string
		for _, p := range slices.SortedFunc(maps.Keys(byPolicy), func(a, b launchpolicy.Policy) int { return strings.Compare(describe(a), describe(b)) }) {
			parts = append(parts, strings.Join(byPolicy[p], ", "))
		}
		return launchpolicy.Policy{}, fmt.Errorf("%w: %s; start them in separate sessions", ErrMixed, strings.Join(parts, " and "))
	}
	return first, nil
}

func describe(p launchpolicy.Policy) string {
	var parts []string
	if p.Floor != "" {
		parts = append(parts, "floor "+p.Floor+" "+p.FloorEffort)
	}
	if p.Model != "" {
		parts = append(parts, "model "+p.Model+" "+p.Effort)
	}
	if len(parts) == 0 {
		return "no floor"
	}
	return strings.Join(parts, ", ")
}
