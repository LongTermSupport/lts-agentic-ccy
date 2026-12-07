package bashlimits

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/proc"
)

// shippedExemptions and shippedDaemonOwned are the tables the gate runs with, before the tests
// add fixtures to them.
var (
	shippedExemptions  []Exemption
	shippedDaemonOwned []Exemption
)

// fixtureExemptions are the kinds of file the tests' fixture trees use to exercise the test-code
// and unjudged paths of the gate. This repository has no such files, so they are not in the
// shipped table; the tests add them for the run only.
var fixtureExemptions = []Exemption{
	{"scripts/test-*.bash", "test suites drive a command or library", true, false},
	{"tests/", "test suites and fixtures drive a command or library", true, false},
	{".semgrep/", "rule fixtures: full of the patterns the rules flag", true, true},
	{"files/home/.local/share/vmtest/guest-acceptance-*.bash", "guest-side acceptance checkers", true, false},
	{"files/home/.local/share/vmtest/guest-prepare-*.bash", "guest-side test fixtures", true, false},
	{"vendor/", "third-party code, never edited here", false, true},
}

func TestMain(m *testing.M) {
	shippedExemptions = slices.Clone(Exemptions)
	shippedDaemonOwned = slices.Clone(DaemonOwnedFiles)
	Exemptions = slices.Concat(Exemptions, fixtureExemptions)
	os.Exit(m.Run())
}

// An entry that matches no tracked file exempts nothing today and silently exempts whatever is
// added there later: the tables hold only paths this repository has.
func TestEveryShippedExemptionMatchesATrackedFile(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "ls-files", "-z", "--cached"}, Dir: root})
	if err != nil || res.Code != 0 {
		t.Fatalf("git ls-files: %v %+v", err, res)
	}
	tracked := strings.Split(res.Stdout, "\x00")
	for _, e := range slices.Concat(shippedExemptions, shippedDaemonOwned) {
		matched := slices.ContainsFunc(tracked, func(p string) bool {
			if p == "" {
				return false
			}
			hit, matchErr := matchPattern(e.Pattern, path.Clean(p))
			if matchErr != nil {
				t.Fatalf("%q does not parse as a path pattern: %v", e.Pattern, matchErr)
			}
			return hit
		})
		if !matched {
			t.Errorf("%q matches no tracked file: delete the entry, or add it when the files arrive", e.Pattern)
		}
	}
}
