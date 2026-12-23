package tokenfailover

// DefaultMaxUsage is the percentage of a window above which the failover moves a session off its
// token: the usage report flags the same tokens the failover would act on.
const DefaultMaxUsage = defaultMaxUsage

// Declared reads a token lists file into each declared session's tiers, in the order the file
// prefers them: a tier is the tokens a comma joins on the line, and a token with no comma is a tier
// of its own. A line the failover would refuse is refused here too.
func Declared(data []byte) (map[string][][]string, error) {
	lists, err := parseLists(data)
	if err != nil {
		return nil, err
	}

	out := make(map[string][][]string, len(lists))
	for _, l := range lists {
		out[l.name] = l.tiers
	}

	return out, nil
}

// Tokens is every token of the tiers, flat, in the order of the line.
func Tokens(tiers [][]string) []string {
	var out []string

	for _, tier := range tiers {
		out = append(out, tier...)
	}

	return out
}
