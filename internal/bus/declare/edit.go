package declare

import (
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/bus/pycompat"
)

// MarkAbsent is text with the team's `state: absent` and `purge:` set and every other line as
// it was, which is what takes a team down: its data is kept unless purge. A team not declared
// is a usage mistake; a key with lines nested under it, and an edit that does not read back as
// asked, are refused.
func MarkAbsent(text, team string, purge bool) (string, error) {
	declaredTeam, err := find1(text, team)
	if err != nil {
		return "", err
	}
	lines := pycompat.SplitLines(text, true)
	teamKey, named := find(declaredTeam.raw, keyTeam)
	if !named {
		return "", refusedf("team %s's entry has no team key", team)
	}
	// Every key of an item sits in the column of its team key.
	pad := strings.Repeat(" ", strings.Index(bare(lines[teamKey.index]), keyTeam))
	var added []string
	want := "false"
	if purge {
		want = "true"
	}
	for _, kv := range [][2]string{{"state", stateAbsent}, {"purge", want}} {
		key, line := kv[0], kv[0]+": "+kv[1]+"\n"
		k, set := find(declaredTeam.raw, key)
		if !set {
			added = append(added, pad+line)
			continue
		}
		if len(k.nested) > 0 {
			return "", refusedf("team %s's %s has nested lines; set it by hand", team, key)
		}
		// What stands before the key, a list dash included, stays.
		before, _, found := strings.Cut(bare(lines[k.index]), key)
		if !found {
			return "", refusedf("team %s's %s is not on its line; set it by hand", team, key)
		}
		lines[k.index] = before + line
	}
	if !strings.HasSuffix(lines[teamKey.index], "\n") {
		lines[teamKey.index] += "\n"
	}
	// Each missing key goes directly under the team line, so the last one added comes first.
	slices.Reverse(added)
	edited := strings.Join(slices.Insert(lines, teamKey.index+1, added...), "")
	after, err := find1(edited, team)
	if err != nil {
		return "", err
	}
	if got, ok := find(after.raw, "purge"); after.state != stateAbsent || !ok || pycompat.Strip(got.rest) != want {
		return "", refusedf("the edited file does not read back with the team absent; nothing was written")
	}
	return edited, nil
}

// find1 is the team's entry in the declared teams of text.
func find1(text, team string) (entry, error) {
	hv, err := parse(text, teamsKey)
	if err != nil {
		return entry{}, err
	}
	i := slices.IndexFunc(hv.teams, func(e entry) bool { return e.team == team })
	if i < 0 {
		return entry{}, usagef("--team: team %s is not declared in %s", team, teamsKey)
	}
	return hv.teams[i], nil
}
