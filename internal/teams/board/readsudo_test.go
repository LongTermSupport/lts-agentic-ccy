package board

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// sudoLines is every sudo command the pass ran, as a line.
func sudoLines(h rig) []string {
	var lines []string
	for _, c := range h.Fake.Calls() {
		if c.Name == "sudo" {
			lines = append(lines, c.Line())
		}
	}
	return lines
}

// The members are read through sudo -n, which never asks for a password, and a team whose
// homeserver is down is never asked for them at all.
func TestMembersAreReadWithSudoNOnlyAndNeverForADownHomeserver(t *testing.T) {
	h := populated(t)
	h.WriteHostVars(t, teamtest.HostVarsAlpha+"  - team: extra\n    port: 6168\n")
	h.OnDeclare("status", "STATUS\talpha\tcurrent\t-\nSTATUS\textra\tcurrent\t-\n")
	h.On("systemctl list-units", teamtest.UnitAlpha+"agent-bus-hs@extra.service loaded inactive dead x\n", 0)
	if _, err := h.c.Collect(t.Context()); err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	lines := sudoLines(h)
	if !strings.Contains(strings.Join(lines, "\n"), teamtest.SudoBus+"list alpha") {
		t.Fatalf("the up team's members are not read through sudo -n: %q", lines)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "sudo -n ") {
			t.Fatalf("a sudo call that could ask for a password: %q", line)
		}
		if strings.Contains(line, " extra") {
			t.Fatalf("the members of a down homeserver are asked for: %q", line)
		}
	}
}

// A run inside a checkout that no session record and no list of seat checkouts names still
// lists that checkout's seats, as free: the working directory alone is enough.
func TestTheCurrentCheckoutsSeatsAreListedWithNoSessionAndNoRecord(t *testing.T) {
	h := populated(t)
	h.HoldSeat(t, h.Checkout(), "alpha", "1", false)
	if err := os.Remove(filepath.Join(h.Root, "home/.local/state/ccy/sessions/ccy-proj")); err != nil {
		t.Fatal(err)
	}
	h.On("tmux -L ccy list-sessions", "", 0)
	h.On("git rev-parse --is-inside-work-tree", "true\n", 0)
	h.On("git rev-parse --show-toplevel", h.Checkout()+"\n", 0)
	list := filepath.Join(h.Root, "home/.local/state/ccy/seat-checkouts")
	if _, err := os.Stat(list); err == nil {
		t.Fatalf("%s exists before the first pass", list)
	}
	s, err := h.c.Collect(t.Context())
	if err != nil {
		t.Fatalf("%v: %s", err, h.ErrOut.String())
	}
	if got := seatSessions(s, "alpha"); !maps.Equal(got, map[string]string{"1": "free", "dev": "free"}) {
		t.Fatalf("seats %v", got)
	}
}
