package sessions

import (
	"context"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// The next boot's restore runs cc, which refuses a host teamchat below its floor: restore --check
// says so for the cc records that would start one, and for no other (issue 264).
func TestRestoreCheckRefusesACCSeatOnAnOldHostTeamchat(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	w := newSeatWorld(t, h)
	w.seat(t, "repo.1+site.host")
	for name, args := range map[string][]string{"cc-seat": {"--teams", "1@alpha", "--bus"}, "cc-plain": {"--bus"}} {
		recordOnly(t, h, registry.Record{
			Name: name, Dir: w.checkout, Launcher: "/launch/cc", Prefix: "cc", Restore: true, FreshIfNoConversation: true, Args: args,
		})
	}
	h.app.HostTeamchat = func(context.Context) (string, error) { return "v0.1.1 digest\n", nil }
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	if want := "cc-plain RESTORABLE\ncc-seat UNRESTORABLE host-teamchat-unusable\n"; h.stdout() != want {
		t.Fatalf("stdout %q, want %q\nstderr: %s", h.stdout(), want, h.stderr())
	}
	contains(t, "why", h.stderr(), "it is v0.1.1", "play-teamchat.yml")
}
