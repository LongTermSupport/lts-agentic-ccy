package sshalias

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// ErrNotMounted means an alias's key is not among the keys the launch mounts, so its stanza
// would name a file the container does not have.
var ErrNotMounted = errors.New("alias key is not among the keys this launch mounts as files (a key forwarded from an ssh-agent cannot serve an alias)")

// Input is what the launcher knows when it composes the container's ssh configuration.
type Input struct {
	Aliases      []string // the --ssh-alias values, in order
	Keys         []string // the launch's SSH_KEYS, whose position is the key's name in the container
	SELinux      bool     // keys are staged under /root/.ssh/ccy-keys instead of mounted one by one
	Project      string   // the project remote's own alias, or empty
	ExistingB64  string   // the project stanza already composed, base64
	ExistingPins []string // the pins already composed
}

// Output is the whole of what the container is given: every stanza and every pin.
type Output struct {
	B64  string
	Pins []string
}

// Compose resolves each alias, refuses a launch the aliases cannot honestly serve, and appends
// one stanza per alias, naming the path its own key has in the container, after the stanzas the
// launch already has.
func (r Resolver) Compose(ctx context.Context, in Input) (Output, error) {
	out := Output{B64: in.ExistingB64, Pins: slices.Clone(in.ExistingPins)}
	if len(in.Aliases) == 0 {
		return out, nil
	}
	resolved := make([]Resolved, 0, len(in.Aliases))
	for _, alias := range in.Aliases {
		one, err := r.Resolve(ctx, alias)
		if err != nil {
			return Output{}, err
		}
		resolved = append(resolved, one)
	}
	if err := Check(in.Project, resolved); err != nil {
		return Output{}, err
	}
	placed := make([]Placed, 0, len(resolved))
	for _, one := range resolved {
		at := slices.Index(in.Keys, one.Key)
		if at < 0 {
			return Output{}, fmt.Errorf("%s: key %s: %w", one.Host, one.Key, ErrNotMounted)
		}
		if slices.Index(in.Keys[at+1:], one.Key) >= 0 {
			return Output{}, fmt.Errorf("%s: key %s is also given as --ssh-key: %w", one.Host, one.Key, ErrCollision)
		}
		placed = append(placed, Placed{Resolved: one, ContainerKey: containerKey(at, in.SELinux)})
	}
	existing, err := base64.StdEncoding.DecodeString(in.ExistingB64)
	if err != nil {
		return Output{}, fmt.Errorf("the project stanza is not base64: %w", err)
	}
	out.B64 = base64.StdEncoding.EncodeToString(append(existing, Render(placed)...))
	for _, pin := range Pins(placed) {
		if !slices.Contains(out.Pins, pin) {
			out.Pins = append(out.Pins, pin)
		}
	}
	return out, nil
}

// containerKey is the path the launcher gives the key at position i of SSH_KEYS.
func containerKey(i int, staged bool) string {
	if staged {
		return "/root/.ssh/ccy-keys/key_" + strconv.Itoa(i)
	}
	return "/root/.ssh/key_" + strconv.Itoa(i)
}
