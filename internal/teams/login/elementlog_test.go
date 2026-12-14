package login

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/flow"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Element's own output never reaches the terminal: both its streams go to the team's log file.
func TestElementsOwnOutputGoesToItsLogAndNeverToTheTerminal(t *testing.T) {
	h := newRig(t)
	h.withElementProfile(t)
	h.Fake.OnFunc(strings.Fields(teamtest.ClientLaunch), func(c execx.Cmd) (execx.Result, error) {
		if _, err := c.Stdout.Write([]byte("electron chatter on stdout\n")); err != nil {
			return execx.Result{}, err
		}
		if _, err := c.Stderr.Write([]byte("electron chatter on stderr\n")); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, nil
	})
	res, err := h.l.OpenTeam(context.Background(), h.pass(t), "alpha")
	if err != nil || res != flow.Done {
		t.Fatalf("%v %v: %s", res, err, h.ErrOut.String())
	}
	for _, terminal := range []string{h.Out.String(), h.ErrOut.String()} {
		if strings.Contains(terminal, "electron chatter") {
			t.Fatalf("Element's output reached the terminal: %q", terminal)
		}
	}
	logged, err := os.ReadFile(filepath.Clean(filepath.Join(h.l.StateDir, "element-alpha.log")))
	if err != nil {
		t.Fatal(err)
	}
	if string(logged) != "electron chatter on stdout\nelectron chatter on stderr\n" {
		t.Fatalf("log %q", logged)
	}
}

// Setting Element up declares the team's profile in the host_vars file, runs the Element play,
// and only then opens the launcher the play wrote. The declared text is the declare helper's.
func TestElementSetUpDeclaresTheTeamInHostVarsThenPlaysThenOpens(t *testing.T) {
	h := newRig(t)
	h.OnDeclare("element", "CHANGED\tteam alpha\n")
	h.On("systemd-run", "", 0)
	h.On(teamtest.SudoBus+"human devices alpha owner", "DEVICE\ta\t-\n", 0)
	h.Script.Gum = []string{"YES"}
	h.Fake.OnFunc(strings.Fields(h.Host.ElementPlay), func(execx.Cmd) (execx.Result, error) {
		teamtest.MustWrite(t, h.elementLauncher(), "")
		return execx.Result{}, nil
	})
	if _, err := h.l.OpenTeam(context.Background(), h.pass(t), "alpha"); err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	var order []string
	for _, c := range h.Fake.Calls() {
		switch {
		case strings.HasPrefix(c.Line(), h.DeclarePrefix("element")):
			order = append(order, "declare")
			if !strings.HasSuffix(c.Line(), " --file "+h.Host.HostVars+" --team alpha") {
				t.Fatalf("the declare names neither the host_vars file nor the team: %q", c.Line())
			}
		case c.Name == h.Host.ElementPlay:
			order = append(order, "play")
		case strings.HasPrefix(c.Line(), teamtest.ClientLaunch):
			order = append(order, "open")
		}
	}
	if !slices.Equal(order, []string{"declare", "play", "open"}) {
		t.Fatalf("order %v", order)
	}
}
