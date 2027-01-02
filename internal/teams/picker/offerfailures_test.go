package picker

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/flow"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// leavesWithFailure is that err ends the picker with a failure exit, having said why.
func (h rig) leavesWithFailure(t *testing.T, err error, why string) {
	t.Helper()
	if code, ok := flow.ExitCodeOf(err); !ok || code != term.ExitFailure {
		t.Fatalf("want a failure exit, got %v", err)
	}
	if !strings.Contains(h.ErrOut.String(), why) {
		t.Fatalf("stderr %q does not say %q", h.ErrOut.String(), why)
	}
}

// fileAt makes path a file, and dirAt a directory that is not empty: neither can be used as the
// other.
func fileAt(t *testing.T, path string) { t.Helper(); teamtest.MustWrite(t, path, "x") }

func dirAt(t *testing.T, path string) {
	t.Helper()
	teamtest.MustWrite(t, filepath.Join(path, "kept"), "x")
}

func TestCreatingATeamInABuildWithoutTheWizardFails(t *testing.T) {
	h := newRig(t)
	h.p.V2Wizards = nil
	if code := h.p.createTeam(t.Context()); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	h.wantErr(t, "ccy-teams create is not wired in this build.")
}

func TestAMarkerThatCannotBeReadStopsThePicker(t *testing.T) {
	h := newRig(t)
	dirAt(t, h.marker())
	never, err := h.p.askedBefore(h.marker(), "lifting alpha's limit")
	if never {
		t.Fatal("an unreadable marker is not a never")
	}
	h.leavesWithFailure(t, err, "could not be read")
}

func TestANeverThatCannotBeKeptStopsThePicker(t *testing.T) {
	t.Run("its directory cannot be made", func(t *testing.T) {
		h := newRig(t)
		blocked := filepath.Join(h.Root, "blocked")
		fileAt(t, blocked)
		h.leavesWithFailure(t, h.p.keepAnswer(filepath.Join(blocked, "marker"), "Kept."), "the answer could not be kept")
	})
	t.Run("its file cannot be written", func(t *testing.T) {
		h := newRig(t)
		dirAt(t, h.marker())
		h.leavesWithFailure(t, h.p.keepAnswer(h.marker(), "Kept."), "the answer could not be kept")
	})
}

func TestANeverThatCannotBeForgottenIsSaid(t *testing.T) {
	h := newRig(t)
	dirAt(t, h.marker())
	r := h.run1(t)
	if _, err := r.askAgain(t.Context(), h.marker(), "about alpha's limit"); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "the answer could not be forgotten")
}

func TestAnAnswerGumWasNotOfferedStopsThePicker(t *testing.T) {
	h := newRig(t)
	h.Script.Gum = []string{"CHOOSE:something else"}
	_, err := h.p.offer(t.Context(), flow.Here("Update"), "Now?", "Now", "Never")
	h.leavesWithFailure(t, err, "gum returned a choice that was not offered: something else")
}

func TestADescriptionRefusedEveryTimeIsGivenUp(t *testing.T) {
	h := newRig(t)
	h.askAboutAlphasDescription(t)
	h.OnDeclare("check", "")
	h.OnErr(h.DeclarePrefix("check")+" --file "+h.Host.HostVars+" --description bad", "declare: --description: nope", 64)
	h.Script.Gum = []string{"CHOOSE:Describe alpha now", "CHOOSE:bad", "CHOOSE:bad", "CHOOSE:bad"}
	if err := h.p.offerDescriptions(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "Giving up after 3 tries; nothing was changed.")
	if h.Fake.Called(h.DeclarePrefix("describe") + " --file " + h.Host.HostVars + " --team alpha --description bad") {
		t.Fatal("a refused description was written")
	}
}
