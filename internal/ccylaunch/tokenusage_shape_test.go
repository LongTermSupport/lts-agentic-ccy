package ccylaunch

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// shapeValues are what the answer below holds; the shape of each is printed and never the value.
var shapeValues = []string{"someone@example.invalid", "rejected", "org_level_disabled", "1894708000", "0.2", "abc123"}

const shapeHeaders = "HTTP/2 200\r\n" +
	"anthropic-ratelimit-unified-7d-utilization: 0.2\r\n" +
	"anthropic-ratelimit-unified-7d-reset: 1894708000\r\n" +
	"anthropic-ratelimit-unified-7d-surpassed-threshold: true\r\n" +
	"anthropic-ratelimit-unified-overage-status: rejected\r\n" +
	"anthropic-ratelimit-unified-overage-disabled-reason: org_level_disabled\r\n" +
	"x-account: someone@example.invalid\r\n" +
	"x-request: abc123\r\n" +
	"x-empty:\r\n"

func TestShapeSaysTheClassOfEachHeaderValueAndNeverTheValue(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names", "--shape")
	curlAnswering(r, shapeHeaders, `{"type":"message"}`)

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	for _, want := range []string{
		"  header anthropic-ratelimit-unified-7d-utilization fraction\n",
		"  header anthropic-ratelimit-unified-7d-reset whole number\n",
		"  header anthropic-ratelimit-unified-7d-surpassed-threshold flag\n",
		"  header anthropic-ratelimit-unified-overage-status word\n",
		"  header anthropic-ratelimit-unified-overage-disabled-reason word\n",
		"  header x-account other\n",
		"  header x-request other\n",
		"  header x-empty empty\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, value := range shapeValues {
		if strings.Contains(out, value) {
			t.Errorf("output holds a value, %q:\n%s", value, out)
		}
	}
}

func TestShapeSaysTheClassOfEachTopLevelBodyValueAndNeverTheValue(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names", "--shape")
	curlAnswering(r, "HTTP/2 429\r\nserver: x\r\n",
		`{"retry-after":30,"should-retry":false,"share":0.5,"kind":"rate_limit","who":"someone@example.invalid","error":{"a":1},"list":[1]}`)

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	for _, want := range []string{
		"  body-key retry-after whole number\n", "  body-key should-retry flag\n", "  body-key share fraction\n",
		"  body-key kind word\n", "  body-key who other\n", "  body-key error object\n", "  body-key list list\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, value := range []string{"someone@example.invalid", "rate_limit"} {
		if strings.Contains(out, value) {
			t.Errorf("output holds a value, %q:\n%s", value, out)
		}
	}
}

func TestNamesWithoutShapeStaysAsItWas(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--names")
	curlAnswering(r, shapeHeaders, `{"type":"message"}`)

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if !strings.Contains(out, "  header x-account\n") || strings.Contains(out, "fraction") || strings.Contains(out, "  body-key type\n  ") {
		t.Fatalf("--names alone must list names only:\n%s", out)
	}
}

func TestShapeIsAskedWithNamesOnly(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--shape"}, {"--shape", "--json"}} {
		r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", args...)

		code := r.start(t)

		if code != term.ExitUsage || !strings.Contains(r.stderr.String(), "--shape") {
			t.Fatalf("%v: exit %d, stderr %q: want a usage refusal naming --shape", args, code, r.stderr)
		}
		if len(r.curls()) != 0 {
			t.Fatalf("%v: a refused run must not call the API", args)
		}
	}
}
