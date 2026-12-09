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

// An outage is what a server error, a timeout or no answer at all looks like.
func TestAnOutageIsSaidToBeAnOutage(t *testing.T) {
	for _, answer := range []string{"", "gh: HTTP 502", "gh: HTTP 503 Service Unavailable", "dial tcp: i/o timeout", "Get https://api.github.com: no such host"} {
		if said := causeOf(t, answer); !strings.Contains(said, "briefly unavailable") {
			t.Errorf("for %q the launcher says %q: an outage is said to be one", answer, said)
		}
	}
}

// A 403 is an organisation's SSO or a token missing a scope, not an outage: sending the person to a
// status page for it is the same wrong advice a 401 got (review of 0.1.23).
func TestAForbiddenAnswerIsNotSaidToBeAnOutage(t *testing.T) {
	said := causeOf(t, "gh: Resource protected by organization SAML enforcement (HTTP 403)")

	if strings.Contains(said, "briefly unavailable") || !strings.Contains(said, "403") {
		t.Errorf("a 403 is said to be %q: it is a refusal, the answer above names it", said)
	}
}

// The image's entrypoint cannot source the host library, so it holds its own copy of the sentence
// for a rejected token; the two must not drift apart.
func TestTheEntrypointSaysARejectedTokenTheSameWayTheLauncherDoes(t *testing.T) {
	rejected := causeOf(t, "gh: Bad credentials (HTTP 401)")
	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	if !strings.Contains(entrypoint, strings.TrimSpace(rejected)) {
		t.Errorf("entrypoint.sh does not carry the launcher's sentence for a rejected token: %q", rejected)
	}
}
