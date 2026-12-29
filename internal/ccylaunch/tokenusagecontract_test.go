package ccylaunch

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The JSON a consumer allow-lists. Names and meanings only ever gain additions; a name here that
// the output stops carrying, or that docs/ccy.md stops naming, fails.
var (
	usageTopFields   = []string{"schema", "generated_at", "scale", "error", "tokens"}
	usageTokenFields = []string{
		"name", "file", "expires", "status", "reason", "reason_code", "five_hour_pct", "seven_day_pct",
		"resets", "binding_limit", "http_status", "fetched_at", "warnings", "shadowed",
	}
	usageResetFields = []string{"five_hour", "seven_day"}
	// usageOptionalFields are the token members present only when there is something to say.
	usageOptionalFields = []string{"no_5h_window", "overage_status", "overage_disabled_reason", "past_warning_mark", "retry_at"}
	// usageReasonCodes is the closed set of reason_code values: the same fact as reason, in a word
	// a consumer can switch on.
	usageReasonCodes = []string{
		"no-date", "expires-today", "expired", "not-fetched", "stale", "no-response", "unauthorised",
		"rate-limited", "no-limits", "http-error", "no-figures",
	}
)

// usageFields runs --token-usage --json and decodes it.
func usageFields(t *testing.T, r *run, want term.ExitCode) map[string]any {
	t.Helper()
	r.answered(t, want)

	var doc map[string]any
	if err := json.Unmarshal(r.stdout.Bytes(), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, r.stdout)
	}

	everyUnavailableRowHasACode(t, doc)

	return doc
}

// A consumer switches on reason_code, so no unavailable token may be without one.
func everyUnavailableRowHasACode(t *testing.T, doc map[string]any) {
	t.Helper()
	tokens, ok := doc["tokens"].([]any)
	if !ok {
		t.Fatalf("tokens is %v", doc["tokens"])
	}

	for _, token := range tokens {
		if row, isRow := token.(map[string]any); !isRow || row["status"] == "unavailable" && row["reason_code"] == nil {
			t.Errorf("an unavailable token without a reason_code: %v", token)
		}
	}
}

// A lookup that fails names the PATH entry it failed at, which can be under the install's home.
func TestTokenUsageJSONNeverNamesThePathEntryOfAFailedCurlLookup(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	look := r.front.LookPath
	r.front.LookPath = func(name string) (string, error) {
		if name == "curl" {
			return "", &fs.PathError{Op: "stat", Path: filepath.Join(r.home, "bin", "curl"), Err: fs.ErrPermission}
		}

		return look(name)
	}

	doc := usageFields(t, r, term.ExitFailure)

	if want := "could not look for curl (run without --json to see why)"; doc["error"] != want || strings.Contains(r.stdout.String(), r.home) {
		t.Fatalf("error %q, and the output names the home %q:\n%s", doc["error"], r.home, r.stdout)
	}
}

func firstToken(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	tokens, ok := doc["tokens"].([]any)
	if !ok || len(tokens) == 0 {
		t.Fatalf("no tokens: %v", doc)
	}
	row, ok := tokens[0].(map[string]any)
	if !ok {
		t.Fatalf("a token that is not an object: %v", tokens[0])
	}

	return row
}

func TestTokenUsageJSONCarriesTheDocumentedFields(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	doc := usageFields(t, r, term.ExitOK)

	for _, f := range usageTopFields {
		if _, ok := doc[f]; !ok {
			t.Errorf("the document lacks %q", f)
		}
	}

	row := firstToken(t, doc)
	for _, f := range usageTokenFields {
		if _, ok := row[f]; !ok {
			t.Errorf("a token lacks %q", f)
		}
	}

	resets, ok := row["resets"].(map[string]any)
	if !ok {
		t.Fatalf("resets is %v", row["resets"])
	}

	for _, f := range usageResetFields {
		if _, ok := resets[f]; !ok {
			t.Errorf("resets lacks %q", f)
		}
	}
}

func TestEveryUsageFieldIsNamedInTheDocs(t *testing.T) {
	t.Parallel()

	text := fileText(t, filepath.Join(modroot.Dir(t), "docs", "ccy.md"))
	start := strings.Index(text, "### Reading usage without the menu")
	end := strings.Index(text[start:], "\n### ")

	if start < 0 || end < 0 {
		t.Fatal("the usage section is not in docs/ccy.md")
	}

	section := text[start : start+end]

	for _, f := range slices.Concat(usageTopFields, usageTokenFields, usageOptionalFields, usageResetFields, usageReasonCodes) {
		if !strings.Contains(section, "`"+f+"`") {
			t.Errorf("the usage section does not name `%s`", f)
		}
	}
}

func TestTokenUsageReasonCodeIsOneOfTheClosedSet(t *testing.T) {
	t.Parallel()

	staleSetup := func(t *testing.T, r *run) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.pool(), "work.2030-06-01.token"), []byte("\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r.result(t, "work.2030-06-01.token\n200\n0.25\t\t0.6\t\t\n", pinnedNow.Add(-time.Hour))
	}

	cases := []struct {
		name, file, code, headers, want string
		exit                            int
		setup                           func(*testing.T, *run)
	}{
		{name: "no date", file: "plain.token", code: "200", headers: usageHeaders, want: "no-date"},
		{name: "expires today", file: "t.2030-01-15.token", code: "200", headers: usageHeaders, want: "expires-today"},
		{name: "expired", file: "t.2030-01-14.token", code: "200", headers: usageHeaders, want: "expired"},
		{name: "stale", file: "work.2030-06-01.token", code: "200", headers: usageHeaders, want: "stale", setup: staleSetup},
		{
			name: "not fetched", file: "work.2030-06-01.token", code: "200", headers: usageHeaders, want: "not-fetched",
			setup: func(t *testing.T, r *run) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(r.pool(), "work.2030-06-01.token"), []byte("\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				r.result(t, "work.2030-09-01.token\n200\n0.25\t\t0.6\t\t\n", pinnedNow)
			},
		},
		{name: "no response", file: "work.2030-06-01.token", code: "000", exit: 7, want: "no-response"},
		{name: "refused", file: "work.2030-06-01.token", code: "401", headers: "HTTP/2 401\r\n", want: "unauthorised"},
		{name: "forbidden", file: "work.2030-06-01.token", code: "403", want: "unauthorised"},
		{name: "rate limited", file: "work.2030-06-01.token", code: "429", want: "rate-limited"},
		{name: "no limits", file: "work.2030-06-01.token", code: "200", want: "no-limits"},
		{name: "another status", file: "work.2030-06-01.token", code: "503", want: "http-error"},
		{name: "no figures", file: "work.2030-06-01.token", code: "200", headers: "anthropic-ratelimit-unified-5h-utilization: high\n", want: "no-figures"},
		{name: "figures", file: "work.2030-06-01.token", code: "200", headers: usageHeaders, want: ""},
	}

	seen := map[string]bool{}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := reasonCodeOf(t, c.file, c.code, c.headers, c.exit, c.setup)
			if c.want == "" {
				if got != nil {
					t.Fatalf("reason_code %v for a token whose figures were read", got)
				}

				return
			}

			if got != c.want {
				t.Fatalf("reason_code %v, want %q", got, c.want)
			}

			seen[c.want] = true
		})
	}

	for _, code := range usageReasonCodes {
		if !seen[code] {
			t.Errorf("no case produces %q: the closed set and the cases disagree", code)
		}
	}
}

// A credential-shaped string in the environment or in a token file never reaches stdout or stderr,
// in either form of the report.
func TestTokenUsageNeverPrintsACredential(t *testing.T) {
	t.Parallel()

	inEnv := "sk-ant-" + "oat01-" + strings.Repeat("e", 30)
	inFile := "sk-ant-" + "oat01-" + strings.Repeat("t", 30)
	inGH := "ghp" + "_" + strings.Repeat("g", 30)

	for _, args := range [][]string{{"--json"}, {}} {
		for _, answer := range []struct {
			code, headers string
			exit          int
		}{
			{"200", usageHeaders, 0},
			{"401", "HTTP/2 401\r\n", 0},
			{"000", "", 7},
			{"200", "anthropic-ratelimit-unified-5h-utilization: high\n", 0},
			{"503", "", 0},
			{"429", "", 0},
		} {
			code := answer.code
			r := usageRun(t, []string{"work.2030-06-01.token"}, code, answer.headers, args...)
			r.curl(code, answer.headers, answer.exit)
			r.tokenHolding(t, inFile)
			r.env("CLAUDE_CODE_OAUTH_TOKEN=" + inEnv)
			r.env("GH_TOKEN=" + inGH)
			r.start(t)

			out := r.stdout.String() + r.stderr.String()
			for _, secret := range []string{inEnv, inFile, inGH} {
				if strings.Contains(out, secret) {
					t.Errorf("args %v, status %s: a credential reached the output", args, code)
				}
			}

			if out == "" {
				t.Errorf("args %v, status %s: no output at all, the check proves nothing", args, code)
			}
		}
	}
}

// The JSON is what a consumer forwards, so it never names the token directory, which holds the
// install's home.
func TestTokenUsageJSONNeverNamesTheTokenDirectory(t *testing.T) {
	t.Parallel()

	for name, files := range map[string][]string{"no pool": nil, "an empty pool": {}} {
		t.Run(name, func(t *testing.T) {
			r := usageRun(t, files, "200", usageHeaders, "--json")
			doc := usageFields(t, r, term.ExitFailure)

			text, isText := doc["error"].(string)
			if !isText || text == "" || strings.Contains(r.stdout.String(), r.home) {
				t.Fatalf("error %q, and the output names the home %q:\n%s", text, r.home, r.stdout)
			}
		})
	}
}

// reasonCodeOf is the first token's reason_code of a --json run over one file, nil when null.
func reasonCodeOf(t *testing.T, file, code, headers string, exit int, setup func(*testing.T, *run)) any {
	t.Helper()
	r := usageRun(t, []string{file}, code, headers, "--json")
	r.curl(code, headers, exit)

	if setup != nil {
		setup(t, r)
	}

	r.start(t)

	var doc map[string]any
	if err := json.Unmarshal(r.stdout.Bytes(), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, r.stdout)
	}

	everyUnavailableRowHasACode(t, doc)

	got, present := firstToken(t, doc)["reason_code"]
	if !present {
		t.Fatalf("no reason_code key:\n%s", r.stdout)
	}

	return got
}

// The scrub names each directory by its own role, and does nothing for one that is unset: an
// empty path would otherwise put the role between every character of the text.
func TestTokenUsageScrubNamesEachDirectoryByItsRole(t *testing.T) {
	t.Parallel()

	const (
		pool  = "/h/.claude-tokens/ccy/tokens"
		cache = "/h/.claude-tokens/ccy/usage-cache"
	)

	r := &usageReport{dir: pool, cacheDir: cache}

	got := r.scrub("cannot look at " + cache + "/work.result and " + pool + " too")
	if want := "cannot look at the usage cache/work.result and the token directory too"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	if strings.Contains(got, "/h/") {
		t.Errorf("a path survived: %q", got)
	}

	for name, unset := range map[string]*usageReport{
		"nothing set": {},
		"no cache":    {dir: pool},
		"no pool":     {cacheDir: cache},
	} {
		if got := unset.scrub("a plain error"); got != "a plain error" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// A refusal the API makes to a token it will not serve, 403 as 401, reads the same.
func TestTokenUsageForbiddenReadsLikeRefused(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"401", "403"} {
		r := usageRun(t, []string{"work.2030-06-01.token"}, code, "", "--json")
		r.answered(t, term.ExitFailure)

		out := r.stdout.String()
		for _, want := range []string{`"reason": "this token was not authorised to read it"`, `"reason_code": "unauthorised"`, `"http_status": ` + code} {
			if !strings.Contains(out, want) {
				t.Errorf("status %s: output lacks %s:\n%s", code, want, out)
			}
		}
	}
}
