package tokenfailover

// DefaultMaxUsage is the percentage of a window above which the failover moves a session off its
// token: the usage report flags the same tokens the failover would act on.
const DefaultMaxUsage = defaultMaxUsage

// Declared reads a token lists file into each declared session's permitted tokens, in the order
// the file prefers them. A line the failover would refuse is refused here too.
func Declared(data []byte) (map[string][]string, error) {
	lists, err := parseLists(data)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(lists))
	for _, l := range lists {
		out[l.name] = l.tokens
	}

	return out, nil
}
