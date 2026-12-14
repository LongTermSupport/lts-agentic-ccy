package screen

import (
	"strings"
	"testing"
)

// secrets is a corpus of secret-shaped strings: whatever a person types into a dialog or a
// command line puts in a pane. Each is assembled from pieces so that no source line is itself a
// credential for a scanner to flag. A new shape belongs here, not in a one-off test.
func secrets() []string {
	filler := strings.Repeat("Ab1", 12)
	return []string{
		"sk" + "-ant-api03-" + filler,
		"gh" + "p_" + filler,
		"github" + "_pat_11" + filler,
		"AK" + "IA" + strings.Repeat("Z", 16),
		"-----BEGIN " + "OPENSSH PRIVATE" + " KEY-----",
		"https://user:" + "hunter2" + "@example.com/repo.git",
		"pass" + "word: correct-horse",
		"PASS" + "WORD=correct-horse",
		"API" + "_KEY=abc123",
		"export GH" + "_TOKEN=abc123",
		"eyJhbGciOiJIUzI1NiJ9" + "." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0" + "." + "abcdef",
		strings.Repeat("A", 64),
	}
}

func TestExcerptCarriesOnlyTheClassAndAGoldenHeader(t *testing.T) {
	cases := []struct {
		name  string
		class Class
		pane  string
		want  string
	}{
		{"a recognised permission header", Abnormal, lines("Bash command", "   rm -rf build/", "", "Do you want to proceed?", "❯ 1. Yes"), "abnormal: Do you want to proceed?"},
		{"a recognised selection menu", Abnormal, lines("Pick one", "❯ 1. A", "↑/↓ to navigate · enter to select · esc to cancel"), "abnormal: selection menu"},
		{"no header is recognised", Abnormal, lines("something new", "nothing a golden names"), "abnormal"},
		{"the usage limit", UsageLimit, lines("5-hour limit reached ∙ resets 3pm (UTC)"), "usage-limit"},
		{"an empty pane", Abnormal, "", "abnormal"},
	}
	for _, c := range cases {
		if got := NewExcerpt(c.class, c.pane).String(); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestExcerptNeverCarriesASecretShapedString(t *testing.T) {
	for _, secret := range secrets() {
		for name, pane := range map[string]string{
			"on its own line":         lines("Do you want to proceed?", secret, "❯ 1. Yes"),
			"after the header prefix": lines("Do you want to proceed? " + secret),
			"in a command":            lines("Bash command", "  curl -H 'x: "+secret+"'", "Do you want to proceed?"),
		} {
			got := NewExcerpt(Abnormal, pane).String()
			if strings.Contains(got, secret[:min(len(secret), 12)]) {
				t.Errorf("%s, %q: the excerpt %q holds the secret", name, secret, got)
			}
			if got != "abnormal" {
				t.Errorf("%s, %q: got %q, want the class name only (fail closed)", name, secret, got)
			}
		}
	}
}

func TestExcerptFailsClosedOnAWideLine(t *testing.T) {
	pane := lines("Do you want to proceed?", strings.Repeat("word ", 30))
	if got := NewExcerpt(Abnormal, pane).String(); got != "abnormal" {
		t.Fatalf("got %q, want the class name only: a line over 120 columns fails closed", got)
	}
}
