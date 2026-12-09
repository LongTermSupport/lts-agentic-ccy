package defectreport_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/defectreport"
)

const (
	ccyRepo      = "LongTermSupport/lts-agentic-ccy"
	teamchatRepo = "LongTermSupport/lts-agentic-teamchat"
	kitRepo      = "LongTermSupport/lts-agentic-go-kit"
)

func okReport() defectreport.Report {
	return defectreport.Report{
		Tool:     "ccy-sessions",
		Version:  "0.1.20",
		Summary:  "restore --check names no reason for a skipped record",
		Happened: "restore --check printed SKIPPED with nothing after it.",
		Expected: "SKIPPED followed by the reason.",
		Steps:    "1. run ccy-sessions restore --check\n2. read the SKIPPED line",
		Exit:     "1",
	}
}

// Each tool names the repository that owns it, from one table; a tool the table does not hold is
// an error that lists the ones it does, so a session never guesses a repository.
func TestEachToolNamesItsRepository(t *testing.T) {
	for _, c := range []struct{ tool, want string }{
		{"ccy", ccyRepo},
		{"ccy-sessions", ccyRepo},
		{"ccy-teams", ccyRepo},
		{"claude-yolo", ccyRepo},
		{"teamchat", teamchatRepo},
		{"teamchat-admin", teamchatRepo},
		{"go-kit", kitRepo},
		{"CCY-SESSIONS", ccyRepo},
		{" ccy-sessions \t\n", ccyRepo},
	} {
		got, err := defectreport.Repository(c.tool)
		if err != nil || got != c.want {
			t.Fatalf("%q: %q, %v; want %q", c.tool, got, err, c.want)
		}
	}
	_, err := defectreport.Repository("some-other-tool")
	if err == nil || !strings.Contains(err.Error(), "ccy-sessions") || !strings.Contains(err.Error(), "teamchat") {
		t.Fatalf("an unknown tool: %v", err)
	}
}

// The body is built from the named fields only, in a fixed order, and says which repository the
// report is for.
func TestTheBodyHoldsOnlyTheNamedFields(t *testing.T) {
	body, err := defectreport.Body(okReport())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ccy-sessions 0.1.20", "SKIPPED with nothing after it", "SKIPPED followed by the reason",
		"1. run ccy-sessions restore --check", "exit status: 1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("the body lacks %q:\n%s", want, body)
		}
	}
	title, err := defectreport.Title(okReport())
	if err != nil || title != "ccy-sessions: restore --check names no reason for a skipped record" {
		t.Fatalf("title %q, %v", title, err)
	}
}

// A field that is empty is refused, naming it, so a body is never generated half-filled.
func TestAnEmptyRequiredFieldIsRefused(t *testing.T) {
	for _, c := range []struct {
		field string
		drop  func(*defectreport.Report)
	}{
		{"tool", func(r *defectreport.Report) { r.Tool = "" }},
		{"version", func(r *defectreport.Report) { r.Version = "" }},
		{"summary", func(r *defectreport.Report) { r.Summary = "" }},
		{"happened", func(r *defectreport.Report) { r.Happened = "" }},
	} {
		r := okReport()
		c.drop(&r)
		_, err := defectreport.Body(r)
		var missing defectreport.Missing
		if !errors.As(err, &missing) || missing.Field != c.field {
			t.Fatalf("%s: %v", c.field, err)
		}
	}
}

// The summary is one line of at most 120 characters, because it becomes the issue's title; the
// exit status is digits.
func TestTheSummaryAndTheExitStatusAreShapedFields(t *testing.T) {
	long := okReport()
	long.Summary = strings.Repeat("a", 121)
	multi := okReport()
	multi.Summary = "one\ntwo"
	status := okReport()
	status.Exit = "one"
	for name, r := range map[string]defectreport.Report{"long": long, "multi": multi, "status": status} {
		if _, err := defectreport.Body(r); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

// Text that looks like an install detail is refused, naming the field and the class, never the
// text; each class has a case of its own. An install detail in a public issue cannot be retracted.
// The token and key fixtures are assembled here so no literal one sits in the source.
func TestTextThatLooksLikeAnInstallDetailIsRefused(t *testing.T) {
	const path = "a path in a home or checkout directory"
	ghToken := "gh" + "p_" + strings.Repeat("abcdefghij", 4)
	apiKey := "sk-" + "ant-" + "api03-" + strings.Repeat("abcdefgh", 2)
	keyBlock := "-----BEGIN " + "OPENSSH PRIVATE KEY-----"
	for _, c := range []struct{ name, text, class string }{
		{"home path", "it read /home/alex/work/project/.claude/ccy/ccy.env", path},
		{"root path", "it wrote /root/.config/ccy/state", path},
		{"workspace path", "the file /workspace/some-project/go.mod was open", path},
		{"tilde path", "it read ~/.config/ccy/ccy.env", path},
		{"ipv4", "it connected to 192.0.2.40 and hung", "an IP address"},
		{"ipv6", "it connected to 2001:db8:1234:5678::1 and hung", "an IP address"},
		{"email", "reported by someone@example.org", "an e-mail address"},
		{"host", "on the machine build-box.internal it hung", "an internal host name"},
		{"lan host", "on the machine laptop.lan it hung", "an internal host name"},
		{"seat handle", "seat tool-worker.13+machine-one.podman said", "a team or seat handle"},
		{"github token", "with " + ghToken + " set", "a token or key"},
		{"anthropic key", "with " + apiKey + " set", "a token or key"},
		{"private key", keyBlock + " was shown", "a token or key"},
		{"session name", "the session ccy-myproject-ab12 ended", "a session or container name"},
	} {
		r := okReport()
		r.Happened = c.text
		_, err := defectreport.Body(r)
		var refused defectreport.Refusal
		if !errors.As(err, &refused) {
			t.Fatalf("%s: not refused: %v", c.name, err)
		}
		if refused.Field != "happened" || refused.Class != c.class {
			t.Fatalf("%s: refused as %+v", c.name, refused)
		}
		for _, secret := range []string{"alex", "192.0.2.40", "someone", "build-box", "abcdefgh", "myproject", "tool-worker"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("%s: the refusal repeats %q: %v", c.name, secret, err)
			}
		}
	}
}

// Every field is judged, not only the long ones.
func TestEveryFreeTextFieldIsJudged(t *testing.T) {
	const bad = "see /home/alex/x"
	for _, c := range []struct {
		field string
		set   func(*defectreport.Report)
	}{
		{"summary", func(r *defectreport.Report) { r.Summary = bad }},
		{"happened", func(r *defectreport.Report) { r.Happened = bad }},
		{"expected", func(r *defectreport.Report) { r.Expected = bad }},
		{"steps", func(r *defectreport.Report) { r.Steps = bad }},
		{"version", func(r *defectreport.Report) { r.Version = bad }},
	} {
		r := okReport()
		c.set(&r)
		_, err := defectreport.Body(r)
		var refused defectreport.Refusal
		if !errors.As(err, &refused) || refused.Field != c.field {
			t.Fatalf("%s: %v", c.field, err)
		}
	}
}

// Text a report legitimately holds is not refused: commit ids, version numbers, the tools' own
// commands and the generic container paths they print.
func TestOrdinaryReportTextIsNotRefused(t *testing.T) {
	r := okReport()
	r.Happened = "At commit 8442a257246aae62a3d0287a86a46676be27396d (v0.1.20) ccy-start-claude, ccy-teams and " +
		"_ccy-network-policy printed exit 78; /usr/local/bin and /opt/claude-yolo were as built, on port 8448 at 1.2.3."
	if _, err := defectreport.Body(r); err != nil {
		t.Fatal(err)
	}
}
