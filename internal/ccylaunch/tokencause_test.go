package ccylaunch

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// causeOf is what the launcher says is the cause of a failed token-owner lookup, given what
// GitHub's API answered.
func causeOf(t *testing.T, answer string) string {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "ssh-handling.bash")
	cmd := exec.CommandContext(t.Context(), "bash", "-s", "--", lib, answer)
	cmd.Stdin = strings.NewReader("source \"$1\"\ntoken_lookup_cause \"$2\"\n")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("token_lookup_cause failed: %v\n%s", err, out)
	}

	return string(out)
}

// A 401 means the token is bad, and saying GitHub is briefly unavailable sends the person to a
// status page for a problem that retrying never fixes (found on a host run with a rejected
// token).
func TestARejectedTokenIsSaidToBeRejectedNotAnOutage(t *testing.T) {
	for _, answer := range []string{"gh: Bad credentials (HTTP 401)", "HTTP 401: Unauthorized"} {
		said := causeOf(t, answer)

		if !strings.Contains(said, "rejected this token") || strings.Contains(said, "briefly unavailable") {
			t.Errorf("for %q the launcher says %q: a 401 is a bad token, not an outage", answer, said)
		}
	}
}

func TestAnythingElseStillPointsAtGitHubBeingUnavailable(t *testing.T) {
	for _, answer := range []string{"", "gh: HTTP 502", "dial tcp: i/o timeout"} {
		if said := causeOf(t, answer); !strings.Contains(said, "briefly unavailable") {
			t.Errorf("for %q the launcher says %q: only a rejection is told apart", answer, said)
		}
	}
}
