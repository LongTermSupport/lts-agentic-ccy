package ccylaunch

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// curlAnswering makes the fake curl write the headers and the body it was told to, to the files
// it was given, and print the status.
func curlAnswering(r *run, headers, body string) {
	r.runner.OnFunc([]string{"curl"}, func(c execx.Cmd) (execx.Result, error) {
		for flag, content := range map[string]string{"--dump-header": headers, "--output": body} {
			at := slices.Index(c.Args, flag)
			if at < 0 || at+1 >= len(c.Args) {
				return execx.Result{ExitCode: 2}, nil
			}
			if err := os.WriteFile(c.Args[at+1], []byte(content), 0o600); err != nil {
				return execx.Result{}, err
			}
		}
		return execx.Result{Stdout: []byte("200")}, nil
	})
}

// values are what a response holds that the diagnostic must never print.
var secretValues = []string{"VALUE-ONE", "VALUE-TWO", "VALUE-THREE", "0.2"}

func TestNamesPrintsHeaderNamesAndBodyKeysAndNoValue(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names")
	curlAnswering(r,
		"HTTP/2 200\r\nanthropic-ratelimit-unified-7d-utilization: 0.2\r\nX-Some-Header: VALUE-ONE\r\n",
		`{"id":"VALUE-TWO","type":"message","usage":{"nested":"VALUE-THREE"}}`)

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	for _, want := range []string{
		"work\n", "  header anthropic-ratelimit-unified-7d-utilization\n", "  header x-some-header\n",
		"  body-key id\n", "  body-key type\n", "  body-key usage\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, secret := range secretValues {
		if strings.Contains(out, secret) {
			t.Errorf("output holds a value, %q:\n%s", secret, out)
		}
	}
	if strings.Contains(out, "nested") || strings.Contains(out, "HTTP/2") {
		t.Errorf("only top-level body keys and header names are listed:\n%s", out)
	}
}

// A key that is data (an address, an identifier with odd characters, a very long one) is not a
// field name worth showing and may identify an account: it is counted, never printed.
func TestNamesNeverPrintABodyKeyThatIsNotAPlainFieldName(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names")
	curlAnswering(r, "HTTP/2 200\r\nserver: x\r\n",
		`{"type":"message","someone@example.invalid":1,"`+strings.Repeat("k", 70)+`":2}`)

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if strings.Contains(out, "someone") || strings.Contains(out, strings.Repeat("k", 70)) {
		t.Fatalf("a key that is not a plain field name was printed:\n%s", out)
	}
	if !strings.Contains(out, "  body-key type\n") || !strings.Contains(out, "  2 body keys are not plain field names and are not shown\n") {
		t.Fatalf("want the plain key shown and the others counted:\n%s", out)
	}
}

func TestNamesSaysSoWhenTheBodyIsNotAJSONObject(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names")
	curlAnswering(r, "HTTP/2 502\r\nserver: x\r\n", "<html>VALUE-ONE</html>")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if !strings.Contains(out, "  body is not a JSON object\n") || strings.Contains(out, "VALUE-ONE") {
		t.Fatalf("want the body said not to be an object, with no value:\n%s", out)
	}
}

func TestNamesAndJSONAreNotAskedTogether(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names", "--json")

	code := r.start(t)

	if code != term.ExitUsage || !strings.Contains(r.stderr.String(), "--names") {
		t.Fatalf("exit %d, stderr %q: want a usage refusal naming --names", code, r.stderr)
	}
	if len(r.curls()) != 0 {
		t.Fatal("a refused run must not call the API")
	}
}
