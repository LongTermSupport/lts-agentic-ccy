package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What cc says, and which exit it keeps, when a step of its teams start is refused: the seat check,
// the seat take, the launch block, a kit that is not installed, a directory that is not a checkout
// and a session that has no tmux name. cc_teams_* run as cc runs them, against the fake programs.

func TestARefusedSeatCheckSeatTakeOrBlockSaysWhichAndKeepsItsExit(t *testing.T) {
	t.Parallel()

	w := newCcWorld(t)
	checkout := w.repoDir("refused")

	w.set("chosen", "1@dev-team\n")

	choose := w.run(checkout, []string{"FAKE_CHECK_RC=64"}, "CC_TEAMS_BUS=false CC_TEAMS_LIST=dev-team\ncc_teams_choose; echo \"rc=$?\"\n")
	if !strings.Contains(choose.stdout, "rc=64") ||
		!strings.Contains(choose.stderr, "--teams 1@dev-team refused by the seat check (exit 64; the reason is above).") {
		t.Errorf("a refused seat check: %q %q", choose.stdout, choose.stderr)
	}

	take := w.run(checkout, []string{"FAKE_TAKE_RC=3"}, "CC_TEAMS_SEATS=2@dev-team,1@other\ncc_teams_take; echo \"rc=$?\"\n")
	if !strings.Contains(take.stdout, "rc=3") ||
		!strings.Contains(take.stderr, "Not starting: this session could not be seated in 2@dev-team,1@other (exit 3; the reason is above).") {
		t.Errorf("a refused seat take: %q %q", take.stdout, take.stderr)
	}

	if strings.Contains(w.text("ccy-teams.calls"), "describe-seats") {
		t.Error("the launch block is shown for seats that were not taken")
	}

	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")

	block := w.run(checkout, []string{"FAKE_BLOCK_RC=5"}, "CC_TEAMS_SEATS=1@dev-team\ncc_teams_take; echo \"rc=$?\"\n")
	if !strings.Contains(block.stdout, "rc=5") ||
		!strings.Contains(block.stderr, "Not starting: ccy-teams describe-seats --block failed (exit 5; the reason is above).") {
		t.Errorf("a launch block that fails: %q %q", block.stdout, block.stderr)
	}

	if !strings.Contains(w.text("agent-bus.calls"), "seat take 1@dev-team") {
		t.Error("the seats are taken before the block is shown")
	}
}

func TestPrepareRefusesWithoutTheKitACheckoutOrATmuxSessionBeforeAnythingRuns(t *testing.T) {
	t.Parallel()

	w := newCcWorld(t)
	tmp := w.privateDir()
	repo := w.repoDir("prep")

	w.set("chosen", "1@dev-team\n")

	const setup = "CC_TEAMS_BUS=false CC_TEAMS_LIST= CC_TEAMS_SEATS= CC_TEAMS_CMD=()\n"

	missing := filepath.Join(w.root, "no-such-bin", "ccy-teams")
	noKit := w.run(repo, nil, setup+"CC_TEAMS_CCY_TEAMS="+shellQuote(missing)+"\ncc_teams_prepare \""+tmp+"\"; echo \"rc=$?\"\n")

	if !strings.Contains(noKit.stdout, "rc=78") ||
		!strings.Contains(noKit.stderr, "--teams and --bus need "+missing+" on this host, and it is not installed: run play-claude-yolo.yml.") {
		t.Errorf("a kit that is not installed: %q %q", noKit.stdout, noKit.stderr)
	}

	plain := filepath.Join(w.root, "plain-dir")
	if err := os.MkdirAll(plain, 0o750); err != nil {
		t.Fatal(err)
	}

	notGit := w.run(plain, nil, setup+"cc_teams_prepare \""+tmp+"\"; echo \"rc=$?\"\n")
	if !strings.Contains(notGit.stdout, "rc=78") ||
		!strings.Contains(notGit.stderr, "cc --teams and cc --bus run in a git checkout: the seats live there.") {
		t.Errorf("a directory that is not a checkout: %q %q", notGit.stdout, notGit.stderr)
	}

	if w.text("ccy-teams.calls") != "" || w.text("agent-bus.calls") != "" {
		t.Errorf("a refused start asked the chooser or made a seat: %q %q", w.text("ccy-teams.calls"), w.text("agent-bus.calls"))
	}

	noSession := w.run(repo, nil, setup+"ccy_tmux_current_session() { return 1; }\ncc_teams_prepare \""+tmp+"\"; echo \"rc=$? cmd=${#CC_TEAMS_CMD[@]}\"\n")
	if !strings.Contains(noSession.stdout, "rc=78 cmd=0") {
		t.Errorf("a session with no tmux name is refused with 78 and no command is built: %q %q", noSession.stdout, noSession.stderr)
	}
}
