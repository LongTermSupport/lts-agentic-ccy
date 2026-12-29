package ccylaunch

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Ports the cases of test-ccy-token-usage-command.bash of fedora-desktop that tokenusage_test.go
// held only in part: which file of a name is sent, what the run touches, the cache's one entry per
// name, a TTL of nought, and the JSON form of each refusal.

// fedWith is whether the curl call was fed the token the pool file name holds.
func fedWith(c execx.Cmd, file string) bool {
	return c.Feed != nil && c.Feed.Secret.Is("secret-"+file)
}

// usageDoc is the part of the --json document these cases read.
type usageDoc struct {
	Scale  string  `json:"scale"`
	Error  *string `json:"error"`
	Tokens []struct {
		Name     string   `json:"name"`
		File     string   `json:"file"`
		Status   string   `json:"status"`
		Reason   *string  `json:"reason"`
		Warnings []string `json:"warnings"`
		Shadowed []string `json:"shadowed"`
	} `json:"tokens"`
}

func parseUsage(t *testing.T, r *run) usageDoc {
	t.Helper()

	var doc usageDoc
	if err := json.Unmarshal(r.stdout.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
	}

	return doc
}

func TestTokenUsageSendsTheEarliestFileOfEachNameAndNeverAShadowedOne(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token", "work.2030-09-01.token", "other.2030-07-01.token"}, "200", usageHeaders, "--json")
	r.answered(t, term.ExitOK)

	calls := r.curls()
	if len(calls) != 2 {
		t.Fatalf("%d curl calls, want one per name (2)", len(calls))
	}

	for _, file := range []string{"work.2030-06-01.token", "other.2030-07-01.token"} {
		if n := len(slices.DeleteFunc(slices.Clone(calls), func(c execx.Cmd) bool { return !fedWith(c, file) })); n != 1 {
			t.Errorf("%s was sent %d times, want once", file, n)
		}
	}

	for _, c := range calls {
		if fedWith(c, "work.2030-09-01.token") {
			t.Error("the shadowed later file of a name was sent")
		}
	}
}

func TestTokenUsageCallsNothingButCurl(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders)
	r.answered(t, term.ExitOK)

	for _, c := range r.runner.Calls() {
		if c.Name != "curl" {
			t.Errorf("the run called %s %q: no engine, tmux or other program belongs in it", c.Name, c.Args)
		}
	}
}

// pathsUnder is every path under root, relative to it.
func pathsUnder(t *testing.T, root string) []string {
	t.Helper()

	var paths []string

	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}

		paths = append(paths, rel)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return paths
}

func TestTokenUsageWritesNothingButItsCacheAndLeavesTheWorkingDirectoryAlone(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders)
	tmp := r.front.getenv("TMPDIR")
	homeBefore, cwdBefore := pathsUnder(t, r.home), pathsUnder(t, ".")

	r.answered(t, term.ExitOK)

	homeAfter := pathsUnder(t, r.home)
	cache := filepath.Join(".claude-tokens", "ccy", "usage-cache")

	for _, path := range homeAfter {
		if !slices.Contains(homeBefore, path) && path != cache && !strings.HasPrefix(path, cache+string(filepath.Separator)) {
			t.Errorf("the run made %s in HOME, outside its cache", path)
		}
	}

	for _, path := range homeBefore {
		if !slices.Contains(homeAfter, path) {
			t.Errorf("the run removed %s from HOME", path)
		}
	}

	if got := pathsUnder(t, "."); !slices.Equal(got, cwdBefore) {
		t.Errorf("the working directory changed: %q, was %q", got, cwdBefore)
	}

	if left := pathsUnder(t, tmp); len(left) != 1 {
		t.Errorf("the run left %q in TMPDIR", left)
	}
}

func TestTokenUsageCacheHoldsOneEntryPerNameRead(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"a.2030-06-01.token", "b.2030-07-01.token", "b.2030-08-01.token"}, "200", usageHeaders)
	r.answered(t, term.ExitOK)

	entries, err := os.ReadDir(r.cache())
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}

	if want := []string{"a.result", "b.result"}; !slices.Equal(names, want) {
		t.Fatalf("the cache holds %q, want %q: one entry per name read and no part-files", names, want)
	}
}

func TestTokenUsageTTLOfNoughtFetchesOverAFreshEntry(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders)
	r.env("CCY_USAGE_TTL=0")
	r.result(t, "work.2030-06-01.token\n200\n0.5\t\t0.5\t\t\n", pinnedNow)
	r.answered(t, term.ExitOK)

	if len(r.curls()) != 1 {
		t.Fatalf("%d curl calls over a fresh entry with a TTL of nought, want 1", len(r.curls()))
	}

	if !strings.Contains(r.stdout.String(), "25%") || strings.Contains(r.stdout.String(), "50%") {
		t.Errorf("the figures are the cached ones, not a fresh read:\n%s", r.stdout)
	}
}

func TestTokenUsageARefusalIsServedFromTheCacheNotAskedAgain(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "401", "HTTP/2 401\r\n", "--json")
	r.answered(t, term.ExitFailure)

	first := len(r.curls())
	if first != 1 {
		t.Fatalf("%d curl calls on the first run, want 1", first)
	}

	r.stdout.Reset()
	r.answered(t, term.ExitFailure)

	if len(r.curls()) != first {
		t.Errorf("a cached 401 was fetched again: %d calls", len(r.curls()))
	}

	if !strings.Contains(r.stdout.String(), "this token was not authorised to read it") {
		t.Errorf("the second run does not report the refusal:\n%s", r.stdout)
	}
}

func TestTokenUsageJSONSaysWhyWhenNoTokenCanBeRead(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"old.2030-01-14.token"}, "200", usageHeaders, "--json")
	r.answered(t, term.ExitFailure)

	doc := parseUsage(t, r)
	if doc.Error == nil || *doc.Error != "usage could not be read for any token" {
		t.Errorf("the global error is %v", doc.Error)
	}

	if len(doc.Tokens) != 1 || doc.Tokens[0].Status != "unavailable" || doc.Tokens[0].Reason == nil || !strings.Contains(*doc.Tokens[0].Reason, "expired on 2030-01-14") {
		t.Errorf("the token does not say why: %+v", doc.Tokens)
	}
}

func TestTokenUsageJSONOfAnEmptyPoolAndOfNoCurlNamesTheErrorWithNoTokens(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{}, "200", usageHeaders, "--json")
	r.answered(t, term.ExitFailure)

	doc := parseUsage(t, r)
	if doc.Error == nil || *doc.Error != "no tokens in the token directory (create one with: ccy --create-token)" || len(doc.Tokens) != 0 {
		t.Errorf("an empty pool: error %v, %d tokens", doc.Error, len(doc.Tokens))
	}

	r = usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	look := r.front.LookPath
	r.front.LookPath = func(name string) (string, error) {
		if name == "curl" {
			return "", exec.ErrNotFound
		}

		return look(name)
	}
	r.answered(t, term.ExitFailure)

	doc = parseUsage(t, r)
	if doc.Error == nil || *doc.Error != "needs curl (run play-claude-yolo.yml)" || len(doc.Tokens) != 0 {
		t.Errorf("no curl: error %v, %d tokens", doc.Error, len(doc.Tokens))
	}
}

func TestTokenUsageScaleSwitchIsInTheDocumentAndAMismatchIsUnavailable(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "anthropic-ratelimit-unified-5h-utilization: 34\n", "--json")
	r.answered(t, term.ExitFailure)

	doc := parseUsage(t, r)
	if doc.Scale != "fraction" || len(doc.Tokens) != 1 || doc.Tokens[0].Status != "unavailable" {
		t.Errorf("a figure of 34 under the fraction scale: scale %q, tokens %+v", doc.Scale, doc.Tokens)
	}

	r = usageRun(t, []string{"work.2030-06-01.token"}, "200", "anthropic-ratelimit-unified-5h-utilization: 34\n", "--json")
	r.env("CCY_USAGE_SCALE=percent")
	r.answered(t, term.ExitOK)

	if doc = parseUsage(t, r); doc.Scale != "percent" || len(doc.Tokens) != 1 || doc.Tokens[0].Status != "ok" {
		t.Errorf("the percent scale: scale %q, tokens %+v", doc.Scale, doc.Tokens)
	}
}

func TestTokenUsageAFileNameHoldingAQuoteStaysValidJSONThroughTheWholeRun(t *testing.T) {
	t.Parallel()

	r := usageRun(t, nil, "200", usageHeaders, "--json")
	mkdirAll(t, r.pool())

	name := `we"ird.2030-06-01.token`
	if err := rootfs.WriteFile(filepath.Join(r.pool(), name), []byte("secret-"+name+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.answered(t, term.ExitOK)

	doc := parseUsage(t, r)
	if len(doc.Tokens) != 1 || doc.Tokens[0].Name != `we"ird` || doc.Tokens[0].File != name || doc.Tokens[0].Status != "ok" {
		t.Errorf("the awkward name was not read normally: %+v", doc.Tokens)
	}
}

func TestTokenUsageAnExpiredFileShadowingARenewalIsReportedAndOnlyItsOwnNameIsIsolated(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"w.2030-01-14.token", "w.2030-08-01.token", "wx.2030-06-01.token"}, "200", usageHeaders, "--json")
	r.answered(t, term.ExitOK)

	doc := parseUsage(t, r)
	if len(doc.Tokens) != 2 {
		t.Fatalf("%d rows, want one per name: %+v", len(doc.Tokens), doc.Tokens)
	}

	w, wx := doc.Tokens[0], doc.Tokens[1]
	if w.Name != "w" {
		w, wx = wx, w
	}

	if w.Status != "unavailable" || w.Reason == nil || !strings.Contains(*w.Reason, "expired on 2030-01-14") {
		t.Errorf("the expired file is not reported as such: %+v", w)
	}

	if !slices.Equal(w.Shadowed, []string{"w.2030-08-01.token"}) || len(w.Warnings) != 1 ||
		!strings.Contains(w.Warnings[0], "SHADOWED RENEWAL") || !strings.Contains(w.Warnings[0], "remove w.2030-01-14.token") {
		t.Errorf("the renewal it shadows is not named: shadowed %q, warnings %q", w.Shadowed, w.Warnings)
	}

	if wx.Status != "ok" || len(wx.Shadowed) != 0 || len(wx.Warnings) != 0 {
		t.Errorf("a name that starts with the other's was mixed into it: %+v", wx)
	}

	calls := r.curls()
	if len(calls) != 1 || !fedWith(calls[0], "wx.2030-06-01.token") {
		t.Errorf("%d curl calls: only the one usable file, wx's, may be sent", len(calls))
	}
}

func TestTokenUsageHelpNamesTheOptionAndTheJSONKeys(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	golden, err := filepath.Glob(filepath.Join("difftest", "testdata", "golden", "help-*.txt"))
	if err != nil || len(golden) == 0 {
		t.Fatalf("no golden help files: %v", err)
	}

	texts := map[string]string{"the launcher": launcher}
	for _, path := range golden {
		texts[path] = fileText(t, path)
	}

	for name, text := range texts {
		for _, want := range []string{"--token-usage [--json]", "five_hour_pct"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q", name, want)
			}
		}
	}
}
