package ccylaunch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cc's agent team bus library puts the desktop session in teams as host members. Each property a
// later edit could quietly lose is checked here against the real library: the argument split, the
// chooser called with the host type and the list it prints checked by the seat check, the seats
// taken as host, the launch block, cc's deny rules and the command line. A fake ccy-teams and a
// fake agent-bus stand in for the two programs and log every call.

func (w *ccWorld) lines(name string) []string {
	w.t.Helper()

	text := strings.TrimSuffix(w.text(name), "\n")
	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

func TestPrepareStopsBeforeAnythingIsMadeWhenTheStartIsRefused(t *testing.T) {
	t.Parallel()

	w := newCcWorld(t)
	repo, tmp := w.repoDir("repo"), w.privateDir()

	w.set("chosen", "1@dev-team\n")

	failed := w.run(repo, []string{"FAKE_TAKE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS= CC_TEAMS_CMD=()\ncc_teams_prepare \""+tmp+"\"\necho \"rc=$? cmd=${#CC_TEAMS_CMD[@]}\"\n")
	if !strings.Contains(failed.stdout, "rc=1 cmd=0") {
		t.Errorf("seats that cannot be taken stop prepare before any command is built: %q %q", failed.stdout, failed.stderr)
	}

	w.set("chosen", "")

	quiet := w.run(repo, nil, "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS= CC_TEAMS_CMD=()\ncc_teams_prepare \""+tmp+"\"\necho after\n")
	if quiet.code != 0 || strings.Contains(quiet.stdout, "after") {
		t.Errorf("leaving the chooser ends cc quietly, not on to the command: exit %d %q", quiet.code, quiet.stdout)
	}

	w.set("chosen", "1@dev-team\n")

	untouched := w.repoDir("untouched")

	if r := w.run(untouched, []string{"FAKE_CHOOSE_RC=1"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=\ncc_teams_prepare \""+tmp+"\"\n"); r.code != 1 {
		t.Errorf("a declined consent: exit %d, want 1", r.code)
	}

	if _, err := os.Stat(filepath.Join(untouched, ".claude", "ccy")); err == nil {
		t.Error("a declined consent made .claude/ccy/ in the checkout")
	}

	bus := w.repoDir("bus")
	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")

	if r := w.run(bus, nil, "CC_TEAMS_BUS=true CC_TEAMS_LIST= CC_TEAMS_SEATS=\ncc_teams_prepare \""+tmp+"\"\nprintf '%s\\n' \"${CC_TEAMS_CMD[@]}\" >\"$FAKE_WORK/buscmd\"\n"); r.code != 0 {
		t.Errorf("--bus prepare: exit %d\n%s", r.code, r.stderr)
	}

	if cmd := w.lines("buscmd"); len(cmd) < 10 || !slices.Equal(cmd[7:], []string{"", "true", "--"}) {
		t.Errorf("--bus: cc-run gets no seats and the bus flag: %q", cmd)
	}

	if got := w.lines("ccy-teams.calls"); !slices.Equal(got, []string{"choose-teams --type=host --bus "}) || len(w.lines("agent-bus.calls")) != 0 {
		t.Errorf("--bus: the consent, no seat (cc-run writes the membership on no team): %q", got)
	}
}
