package restartvm

import "context"

// ByKind is a Winder over both kinds of session: each id goes to the winder of its kind, so the
// barrier sees one answer per session whichever way it is wound down.
type ByKind struct {
	Kinds     map[string]Kind
	Container Winder
	LXC       Winder
}

// CompactAll asks each winder about its own sessions and gives back one result per id. A session
// of no known kind is not compacted, with the reason, and is never dropped: the barrier would
// otherwise count a session it could not place as nothing to wait for.
func (b ByKind) CompactAll(ctx context.Context, ids []string) []Result {
	var containers, guests []string
	var results []Result
	for _, id := range ids {
		switch b.Kinds[id] {
		case Container:
			containers = append(containers, id)
		case LXC:
			guests = append(guests, id)
		default:
			results = append(results, Result{Session: id, Reason: "its kind is not known, so no wind-down was asked of it"})
		}
	}
	if len(containers) > 0 {
		results = append(results, b.Container.CompactAll(ctx, containers)...)
	}
	if len(guests) > 0 {
		results = append(results, b.LXC.CompactAll(ctx, guests)...)
	}
	return results
}
