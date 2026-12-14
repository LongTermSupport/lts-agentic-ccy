package picker

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// sudoLines is every sudo command the run made, as a line, in order.
func sudoLines(h rig) []string {
	var lines []string
	for _, c := range h.Fake.Calls() {
		if c.Name == "sudo" {
			lines = append(lines, c.Line())
		}
	}
	return lines
}

// rawRows is what fzf is handed on its stdin, colour codes and all, for each fzf run.
type rawRows struct {
	inner execx.Runner
	seen  []string
}

func (r *rawRows) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if c.Name == "fzf" && c.Stdin != nil {
		in, err := io.ReadAll(c.Stdin)
		if err != nil {
			return execx.Result{}, err
		}
		r.seen = append(r.seen, string(in))
		c.Stdin = bytes.NewReader(in)
	}
	return r.inner.Run(ctx, c)
}

// recordRawRows has the picker's fzf runs recorded before the scripted fzf answers them.
func recordRawRows(h rig) *rawRows {
	raw := &rawRows{inner: h.Host.Picker.Runner}
	h.Host.Picker.Runner = raw
	return raw
}

// With a credential sudo already honours, Esc leaves with 0 and no password is asked; fzf is
// told to read colour, and a colour terminal gets rows that carry it while NO_COLOR gets none.
func TestPickerWithACachedCredentialAsksNoPasswordAndColoursRowsOnlyOnAColourTerminal(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if slices.Contains(sudoLines(h), "sudo -v") {
		t.Fatalf("a cached credential was asked for again: %q", sudoLines(h))
	}
	if !slices.Contains(h.Script.FzfArgs[0], "--ansi") {
		t.Fatalf("fzf is not told to read colour: %q", h.Script.FzfArgs[0])
	}

	h = newRig(t)
	raw := recordRawRows(h)
	delete(h.Env, "NO_COLOR")
	h.Script.Fzf = []string{"|ABORT"}
	h.run()
	if len(raw.seen) != 1 || !strings.Contains(raw.seen[0], "\x1b[32m") {
		t.Fatalf("rows carry no colour on a colour terminal: %q", raw.seen)
	}

	h = newRig(t)
	raw = recordRawRows(h)
	h.Script.Fzf = []string{"|ABORT"}
	h.run()
	if len(raw.seen) != 1 || strings.Contains(raw.seen[0], "\x1b") {
		t.Fatalf("NO_COLOR rows carry colour: %q", raw.seen)
	}
}

// With no credential, sudo asks once, the reason first; given the password, the picker shows
// the members. Dropping the credential as ccy-teams ends is the app's, asserted by
// TestARunThatMadeSudoReadyDropsTheCredentialLast.
func TestPickerGivenThePasswordShowsTheMembers(t *testing.T) {
	h := newRig(t)
	given := false
	h.Fake.OnFunc(strings.Fields(teamtest.SudoBus+"list alpha"), func(execx.Cmd) (execx.Result, error) {
		if !given {
			return execx.Result{Stderr: []byte("sudo: a password is required\n"), ExitCode: 1}, nil
		}
		return execx.Result{Stdout: []byte(teamtest.BusList)}, nil
	})
	h.OnErr("sudo -n -v", "sudo: a password is required", 1)
	h.Fake.OnFunc([]string{"sudo", "-v"}, func(execx.Cmd) (execx.Result, error) {
		given = true
		return execx.Result{}, nil
	})
	h.Script.Fzf = []string{"|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	for _, want := range []string{"done as root", "play-agent-bus.yml", "agent_bus_read_only_sudoers: false"} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("stderr %q lacks %q", h.ErrOut.String(), want)
		}
	}
	asked := 0
	for _, line := range sudoLines(h) {
		if line == "sudo -v" {
			asked++
		}
	}
	if asked != 1 {
		t.Fatalf("sudo asked %d times: %q", asked, sudoLines(h))
	}
	rows := strings.Join(h.Script.Rows[0], "\n")
	if !strings.Contains(rows, "proj.1+local.podman") || !strings.Contains(rows, "listening") {
		t.Fatalf("the members are not shown: %q", rows)
	}
}

// With the sudoers rule installed, no password is asked, the members and each person's sign-in
// are shown, and the person's devices are read through the rule's second command.
func TestPickerWithTheSudoersRuleAsksNoPasswordAndReadsDevicesThroughIt(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	lines := sudoLines(h)
	if slices.Contains(lines, "sudo -v") {
		t.Fatalf("a password was asked for although the rule reads without one: %q", lines)
	}
	if !slices.Contains(lines, strings.TrimSpace(teamtest.SudoBus)+" human devices alpha owner") {
		t.Fatalf("the person's devices are not read through the rule: %q", lines)
	}
	rows := strings.Join(h.Script.Rows[0], "\n")
	if !strings.Contains(rows, "listening") || !strings.Contains(rows, "never signed in") {
		t.Fatalf("rows %q", rows)
	}
}

// A machine with no teams has nothing to read, so no sudo is run at all.
func TestPickerWithNoTeamsAsksNoSudo(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, "")
	h.On("systemctl list-units", "", 0)
	h.Script.Gum = []string{"NO"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if lines := sudoLines(h); len(lines) != 0 {
		t.Fatalf("sudo ran with no team to read: %q", lines)
	}
}
