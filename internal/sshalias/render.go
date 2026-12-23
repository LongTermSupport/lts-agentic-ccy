package sshalias

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrCollision means two aliases of one launch share a name or a key.
var ErrCollision = errors.New("alias collides with another")

// Placed is a resolved alias with the path its key has inside the container.
type Placed struct {
	Resolved
	ContainerKey string
}

// Check refuses a set of extra aliases that share a name (ssh compares host names without regard
// to case), name the project's own alias, or share a key: each alias reaches one repository
// through its own key, so a key behind two aliases would offer one repository's access under
// another's name.
func Check(project string, extra []Resolved) error {
	names := map[string]string{}
	keys := map[string]string{}
	if project != "" {
		names[strings.ToLower(project)] = project
	}
	for _, a := range extra {
		lower := strings.ToLower(a.Host)
		if first, seen := names[lower]; seen {
			return fmt.Errorf("alias %s is already in use as %s: %w", a.Host, first, ErrCollision)
		}
		names[lower] = a.Host
		if first, seen := keys[a.Key]; seen {
			return fmt.Errorf("aliases %s and %s share the key %s: %w", first, a.Host, a.Key, ErrCollision)
		}
		keys[a.Key] = a.Host
	}
	return nil
}

// Render is the Host stanza of each alias: its own host, port and key, pinned to that key so the
// container's agent keys are never offered under it.
func Render(aliases []Placed) string {
	var out strings.Builder
	for _, a := range aliases {
		fmt.Fprintf(&out, "Host %s\n    HostName %s\n    Port %s\n    User git\n    IdentityFile %s\n    IdentitiesOnly yes\n",
			a.Host, a.Hostname, a.Port, a.ContainerKey)
	}
	return out.String()
}

// Pins is every distinct host:port the entrypoint must pin in known_hosts, in order, leaving out
// plain github.com:22, which it pins already.
func Pins(aliases []Placed) []string {
	var pins []string
	for _, a := range aliases {
		pin := a.Hostname + ":" + a.Port
		if pin != "github.com:22" && !slices.Contains(pins, pin) {
			pins = append(pins, pin)
		}
	}
	return pins
}
