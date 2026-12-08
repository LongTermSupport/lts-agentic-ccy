package lxcadd

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A refusal of the host_vars file is not asked again: it stops at once, naming the file.
func TestARefusalOfTheFileStopsAtOnceNamingItNotAskedAgain(t *testing.T) {
	r := newRig(t)
	r.answers(choose("container-a"), choose("agent"), choose("agent"), choose("agent"))
	r.OnErr(r.DeclarePrefix("lxc-check"), "declare: agent_bus_lxc_members entries 1 and 2 both declare agent@container-a in team alpha\n", 78)
	code := r.run("alpha")
	said := r.ErrOut.String()
	if code != 78 || strings.Contains(said, "Try again") || strings.Contains(said, "Giving up") {
		t.Fatalf("exit %d:\n%s", code, said)
	}
	if n := strings.Count(strings.Join(r.Script.GumLog, "\n"), "User in container-a"); n != 1 {
		t.Fatalf("the user was asked %d times", n)
	}
	wants := []string{
		"entries 1 and 2 both declare agent@container-a", term.AbbrevHome(r.Host.HostVars, r.Host.Home),
		"not asked again", "ccy-teams lxc-add alpha again", "nothing was changed",
	}
	for _, want := range wants {
		if !strings.Contains(said, want) {
			t.Fatalf("stderr lacks %q:\n%s", want, said)
		}
	}
	if r.addLine() != "" || len(r.applied) != 0 {
		t.Fatalf("add %q applied %v", r.addLine(), r.applied)
	}
}

// A declare.py that crashes is said as a failure of declare.py, not as a refusal of the file,
// and is not asked again.
func TestACheckThatCrashesIsAFailureNotARefusalOfTheFile(t *testing.T) {
	r := newRig(t)
	r.answers(choose("container-a"), choose("agent"), choose("agent"), choose("agent"))
	r.OnErr(r.DeclarePrefix("lxc-check"), "Traceback (most recent call last):\n", 1)
	code := r.run("alpha")
	said := r.ErrOut.String()
	if code != term.ExitFailure || strings.Contains(said, "refusal of") || strings.Contains(said, "Try again") ||
		!strings.Contains(said, "declare.py failed (exit 1)") || !strings.Contains(said, "Traceback") {
		t.Fatalf("exit %d:\n%s", code, said)
	}
	if n := strings.Count(strings.Join(r.Script.GumLog, "\n"), "User in container-a"); n != 1 {
		t.Fatalf("the user was asked %d times", n)
	}
}
