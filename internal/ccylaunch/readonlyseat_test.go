package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// blockOf is a marked block of the real entrypoint, so the tests run the text the image runs.
func blockOf(t *testing.T, name string) string {
	t.Helper()
	return between(t, fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh")), "# >>> "+name+"\n", "# <<< "+name+"\n")
}

// A read-only seat (a teamchat liaison) is given no forge token on purpose, so the entrypoint's
// token check lets it start; every other launch still needs one (issue 203).
func TestTheTokenCheckLetsAReadOnlySeatStartWithoutAToken(t *testing.T) {
	t.Parallel()

	block := blockOf(t, "TOKEN-CHECK")
	cases := []struct {
		name, env string
		want      int
	}{
		{"no token, no mode", "unset GH_TOKEN CCY_READONLY_SEAT", 1},
		{"no token, read-only seat", "unset GH_TOKEN; export CCY_READONLY_SEAT=1", 0},
		{"a token, no mode", "export GH_TOKEN=x; unset CCY_READONLY_SEAT", 0},
		{"no token, the mode set to something else", "unset GH_TOKEN; export CCY_READONLY_SEAT=0", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runBash(t, c.env+"\n"+block)
			if got.code != c.want {
				t.Fatalf("exit %d, want %d (%s)", got.code, c.want, got.stderr)
			}
			if c.want == 1 && !strings.Contains(got.stderr, "GH_TOKEN") {
				t.Errorf("the refusal does not name GH_TOKEN: %s", got.stderr)
			}
		})
	}
}

// A read-only seat never logs gh in: it holds no token, and the login would fail.
func TestTheGhLoginIsSkippedForAReadOnlySeatAndRunForAnyOther(t *testing.T) {
	t.Parallel()

	block := blockOf(t, "GH-LOGIN")
	for _, c := range []struct {
		name, mode string
		wantCalls  bool
	}{{"read-only seat", "export CCY_READONLY_SEAT=1", false}, {"worker", "unset CCY_READONLY_SEAT", true}} {
		t.Run(c.name, func(t *testing.T) {
			home, calls := t.TempDir(), filepath.Join(t.TempDir(), "gh-calls")
			script := "export HOME=" + home + " GH_TOKEN=x; unset GITHUB_USERNAME\n" + c.mode + "\n" +
				"gh() { echo \"gh $*\" >>" + calls + "; return 0; }\n" + block
			if got := runBash(t, script); got.code != 0 {
				t.Fatalf("exit %d: %s", got.code, got.stderr)
			}
			_, err := os.Stat(calls)
			if called := err == nil; called != c.wantCalls {
				t.Fatalf("gh called: %v, want %v", called, c.wantCalls)
			}
		})
	}
}

// A read-only seat keeps the agent's state in the session's own seat directory, never in the
// checkout it cannot write; every other seat keeps it where it always did.
func TestAReadOnlySeatKeepsItsStateBesideTheCheckoutNotInIt(t *testing.T) {
	t.Parallel()

	block := blockOf(t, "STATE-DIR")
	if !strings.Contains(block, paths.SessionSeatMount+"/") {
		t.Fatalf("the entrypoint's state directory is not under %s, where the launch mounts the session's seats", paths.SessionSeatMount)
	}
	for _, c := range []struct{ name, mode, wantState string }{
		{"read-only seat", "export CCY_READONLY_SEAT=1", "seats/claude-state"},
		{"worker", "unset CCY_READONLY_SEAT", "ws/.claude/ccy"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, target := runStateDir(t, block, c.mode)
			if want := filepath.Join(root, c.wantState); target != want {
				t.Fatalf("state is %s, want %s", target, want)
			}
			_, wsErr := os.Stat(filepath.Join(root, "ws", ".claude"))
			if c.name == "read-only seat" && wsErr == nil {
				t.Error("a read-only seat's start created .claude inside the checkout")
			}
		})
	}
}

// runStateDir runs the STATE-DIR block in a throwaway root, with the checkout, the seat mount and
// the agent's home state link under it, and returns the root and where the link points.
func runStateDir(t *testing.T, block, mode string) (root, target string) {
	t.Helper()
	root = t.TempDir()
	ws, seats, link := filepath.Join(root, "ws"), filepath.Join(root, "seats"), filepath.Join(root, "dot-claude")
	for _, d := range []string{ws, seats} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	text := strings.NewReplacer(paths.SessionSeatMount, seats, "/workspace", ws, "/root/.claude", link).Replace(block)
	if got := runBash(t, mode+"\nset -e\n"+text); got.code != 0 {
		t.Fatalf("exit %d: %s", got.code, got.stderr)
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	return root, target
}
