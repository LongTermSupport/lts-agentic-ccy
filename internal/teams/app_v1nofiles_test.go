package teams

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Plan 00037 (issue 299): a v1 team is listed and taken down on a checkout that holds none of
// fedora-desktop's v1 helpers or installer sources, and no helper of it is run.
func TestAV1TeamIsListedAndTakenDownWithNoV1FilesInTheCheckout(t *testing.T) {
	w := teamtest.Populated(t)
	console := teamtest.Interactive(t, w)
	console.Script.SkipStyle = true
	// No backup, then take it down keeping its data.
	console.Script.Gum = []string{"NO", "CHOOSE:Take it down, keep its data"}
	for _, gone := range []string{"helpers", "files"} {
		if err := os.RemoveAll(filepath.Join(w.Root, gone)); err != nil {
			t.Fatal(err)
		}
	}
	stamp := filepath.Join(w.Host.AppliedDir, "alpha.json")
	teamtest.MustWrite(t, stamp, "{}")
	w.On("sudo -n -v", "", 0)
	installer := "sudo -n /usr/local/sbin/agent-bus-install remove --team alpha"
	w.Fake.OnFunc(strings.Fields(installer), func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, os.Remove(stamp)
	})

	app := Wire(w.Host)
	app.Ops.FileExists = func(string) (bool, error) { return true, nil }
	app.Ops.SessionsIn, app.Ops.StoppedIn, app.Ops.TakeStoppedOff, app.Ops.ForgetTeam = nil, nil, nil, nil

	if code := app.Run([]string{"--list"}); code != term.ExitOK || !strings.Contains(w.Out.String(), "alpha") {
		t.Fatalf("list: exit %d: %s%s", code, w.Out.String(), w.ErrOut.String())
	}
	if code := app.Run([]string{"remove", "alpha"}); code != term.ExitOK {
		t.Fatalf("remove: exit %d: %s", code, w.ErrOut.String())
	}
	declared, err := os.ReadFile(w.Host.HostVars)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"    state: absent\n", "    purge: false\n"} {
		if !strings.Contains(string(declared), line) {
			t.Errorf("the host_vars lack %q:\n%s", line, declared)
		}
	}
	removed := false
	for _, c := range w.Fake.Calls() {
		if strings.Contains(c.Line(), "helpers.agent_bus") {
			t.Errorf("a v1 helper was run: %s", c.Line())
		}
		removed = removed || c.Line() == installer
	}
	if !removed {
		t.Error("the installer did not take the team down")
	}
}
