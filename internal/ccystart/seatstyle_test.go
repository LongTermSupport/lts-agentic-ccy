package ccystart

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

const styleWords = "seat output style"

func withStyle(t *testing.T, f fixture) {
	t.Helper()
	writeFile(t, filepath.Join(f.paths.Teamchat, "plugin/teamchat/output-styles/seat.md"), "---\nname: seat\n---\n")
}

func TestATeamSeatStartsInTheSeatOutputStyle(t *testing.T) {
	f := newFixture(t)
	withStyle(t, f)
	got := f.goRun(t, v2(envNoSup, "1"), []string{"claude", "--x"})
	want := []string{
		f.paths.TeamchatLink, "run", "--claude", "--kind", "ccy", "--desired", f.paths.TeamchatDesired,
		"--extra-settings", f.paths.SeatSettings, "--", "claude", "--x",
	}
	if got.code != 0 || !slices.Equal(got.argv, want) {
		t.Fatalf("got %d %q, want %q\n%s", got.code, got.argv, want, got.stderr)
	}
	if strings.Contains(got.stderr, styleWords) {
		t.Errorf("a seat with the style is told about it: %s", got.stderr)
	}
}

// Claude Code keeps the default style in silence for a name it cannot resolve, so a kit without
// the file is started as before and the launch says so.
func TestAKitWithoutTheStyleStartsAsBeforeAndSaysSoOnce(t *testing.T) {
	f := newFixture(t)
	got := f.goRun(t, v2(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || slices.Contains(got.argv, "--extra-settings") {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
	if n := strings.Count(got.stderr, styleWords); n != 1 {
		t.Errorf("said %d times: %s", n, got.stderr)
	}
}

// The liaison answers a person in its own terminal, which the style says nobody reads. Its
// launch is the walled one.
func TestTheLiaisonSeatSelectsNoStyle(t *testing.T) {
	f := newFixture(t)
	withStyle(t, f)
	got := f.goRun(t, v2(envNoSup, "1", envReadOnlySeat, "1"), []string{"claude"})
	if got.code != 0 || slices.Contains(got.argv, "--extra-settings") || strings.Contains(got.stderr, styleWords) {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
	if envReadOnlySeat+"=1" != seatwall.ModeVar {
		t.Errorf("the start reads %s, the wall sets %s", envReadOnlySeat, seatwall.ModeVar)
	}
}

func TestASessionThatIsNotATeamSeatSelectsNoStyle(t *testing.T) {
	f := newFixture(t)
	withStyle(t, f)
	got := f.goRun(t, with(envNoSup, "1"), []string{"claude"})
	if got.code != 0 || slices.Contains(got.argv, "--extra-settings") || strings.Contains(got.stderr, styleWords) {
		t.Fatalf("got %d %q\n%s", got.code, got.argv, got.stderr)
	}
}
