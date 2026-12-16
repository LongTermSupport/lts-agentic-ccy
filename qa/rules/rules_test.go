package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

// Each analyzer is proven alone against a fixture: every line the rule must flag carries a
// want comment, and the clean constructs beside them carry none, so a rule that fires too
// much or too little fails here. The fixtures reproduce the defects the tools actually hit.

func TestSubmitUnchecked(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), SubmitUnchecked, "fix/sub/internal/tmuxccy", "fix/sub/badsubmit", "fix/sub/loneenter")
}

func TestTmuxTargets(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TmuxTargets, "fix/internal/tmuxccy", "github.com/LongTermSupport/lts-agentic-go-kit/term")
}

func TestRefusalKind(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), RefusalKind, "fix/internal/declare", "fix/internal/badrefusal")
}

func TestRowKind(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), RowKind, "fix/internal/teams/board", "fix/internal/badrowkind")
}

// A seat session asked as Kind == KindCcy misses a cc seat: the fixture compares both ways
// round and with !=, beside IsSession, another kind and a plain string; an IsSession method,
// which defines the question, is not judged.
func TestSessionKind(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), SessionKind, "fix/internal/badsessionkind")
}

// A seat's member type fixed in the code offers a cc session ccy's seats: the fixture passes a
// literal, a named constant, "" and a folded constant, beside a type computed from the session's
// kind and one passed on; the agentbus client's own default-taking wrapper is not judged.
func TestSeatMemberType(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), SeatMemberType, "fix/internal/agentbus", "fix/internal/badmembertype")
}

// A recorded session's start decided outside conversation.StartPlan: the restore's planner as
// it was, a team restart's resume-only start, a builder held as a value and a lookup error held
// in a variable; the planner itself, the registry's own use, a plain lookup and test files are
// not judged, and a second function in the conversation package is. A StartPlan that starts
// fresh without asking recordedElsewhere, or dropping its answer, is flagged.
func TestStartDecision(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), StartDecision, "fix/internal/registry", "fix/internal/conversation", "fix/internal/badstart",
		"fix/unguarded/internal/conversation", "fix/ignored/internal/conversation", "fix/discarded/internal/conversation")
}

// A recorded launch's conversation selectors read outside registry's selectorOf: ResumeID as it
// was, beside ==, !=, a tagged switch, a named constant and the strings and slices helpers in a
// package that reads records; selectorOf itself, a selector spelled to build arguments, test
// files and a package that reads no record (its own --continue) are not judged.
func TestSelectorParse(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), SelectorParse, "selector/internal/registry", "selector/badreader", "selector/ownflags")
}

// A test that runs a Python file from the source tree without -B leaves a __pycache__ under
// files/, which the release tarball would pack: the fixture runs python3 through os/exec and the
// runner's Cmd, with and without -B and -c, beside another program and a helper outside the tests.
func TestPythonBytecode(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), PythonBytecode, "fix/internal/badpythonbytecode")
}

func TestContainerPidsLimit(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ContainerPidsLimit, "fix/internal/badpids")
}

// A test that skips when a program is not installed turns the gate green on a host that never ran
// it: tmuxccy's three real-tmux tests and ccyguards' jq comparison did, so a runner without the
// program passed without testing it. The fixture skips in the check, with Skipf, SkipNow, in a
// benchmark and in the else of the check, beside a failing check, a root skip, a branch that
// gives up on neither side, and a skip outside the check.
func TestToolMissingSkip(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ToolMissingSkip, "fix/internal/badtoolskip")
}

func TestAllIsValid(t *testing.T) {
	if err := analysis.Validate(All()); err != nil {
		t.Fatal(err)
	}
	if got := len(All()); got != 28 {
		t.Fatalf("want 28 rules, got %d", got)
	}
}

func TestOwnedBy(t *testing.T) {
	cases := []struct {
		pkg, owner string
		want       bool
	}{
		{"github.com/x/internal/execx", "internal/execx", true},
		{"internal/execx", "internal/execx", true},
		{"github.com/x/internal/execx_test", "internal/execx", true},
		{"github.com/x/internal/execx [github.com/x/internal/execx.test]", "internal/execx", true},
		{"github.com/x/internal/notexecx", "internal/execx", false},
		{"github.com/x/internal/execx/sub", "internal/execx", false},
	}
	for _, c := range cases {
		if got := ownedBy(c.pkg, c.owner); got != c.want {
			t.Errorf("ownedBy(%q, %q) = %v, want %v", c.pkg, c.owner, got, c.want)
		}
	}
}
