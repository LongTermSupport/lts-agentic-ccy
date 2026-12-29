package checkoutpin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// extraFile writes the host's extra-mounts file in the rig's home.
func (r *rig) extraFile(t *testing.T, text string) {
	t.Helper()
	dir := filepath.Join(r.home, ".config", "claude-yolo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra-mounts"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A start with no CCY_EXTRA_MOUNTS of its own, as a restore from a long-lived tmux server has,
// carries the file's mounts (issue 279).
func TestExtraMountsAreTheHostFilesThenTheEnvironments(t *testing.T) {
	r := newRig(t)
	file := "# protective settings\n\n-v " + r.dir + ":/opt/a:ro\n--mount type=bind,src=" + r.home + ",dst=/opt/b,ro\n"
	r.extraFile(t, file)
	fromFile := "-v " + r.dir + ":/opt/a:ro --mount type=bind,src=" + r.home + ",dst=/opt/b,ro"

	for name, c := range map[string]struct{ env, want string }{
		"none in the environment":          {"", fromFile + "\n"},
		"one more":                         {"-v /srv:/opt/c:ro", fromFile + " -v /srv:/opt/c:ro\n"},
		"a relaunch that already has them": {fromFile + " -v /srv:/opt/c:ro", fromFile + " -v /srv:/opt/c:ro\n"},
	} {
		r.env["CCY_EXTRA_MOUNTS"] = c.env
		code := r.cmd().ExtraMounts(context.Background(), nil)
		if code != term.ExitOK || r.out.String() != c.want {
			t.Errorf("%s: code %d, stdout %q, want %q; stderr %s", name, code, r.out.String(), c.want, r.err.String())
		}
	}
}

func TestExtraMountsWithNoFileAreTheEnvironmentsAsGiven(t *testing.T) {
	r := newRig(t)
	for env, want := range map[string]string{"": "\n", "-v /srv:/opt/c": "-v /srv:/opt/c\n"} {
		r.env["CCY_EXTRA_MOUNTS"] = env
		if code := r.cmd().ExtraMounts(context.Background(), nil); code != term.ExitOK || r.out.String() != want {
			t.Errorf("%q: code %d, stdout %q", env, code, r.out.String())
		}
	}
}

// With no absolute HOME the file's path would be read from the current directory, the checkout a
// container writes, so the start is refused.
func TestExtraMountsNeedAnAbsoluteHome(t *testing.T) {
	r := newRig(t)
	r.extraFile(t, "-v /srv:/opt/a:ro\n")
	t.Chdir(r.home)
	for _, home := range []string{"", "."} {
		r.env["HOME"] = home
		code := r.cmd().ExtraMounts(context.Background(), nil)
		if code == term.ExitOK || r.out.Len() != 0 || !strings.Contains(r.err.String(), "HOME") {
			t.Errorf("HOME %q: code %d, stdout %q, stderr %q", home, code, r.out.String(), r.err.String())
		}
	}
}

// A source the file names that the host does not have stops the start, naming it, and a line ccy
// cannot judge is refused as CCY_EXTRA_MOUNTS refuses it.
func TestExtraMountsRefuseAMissingSourceAndAnUnreadableLine(t *testing.T) {
	r := newRig(t)
	gone := filepath.Join(r.home, "gone")
	for name, c := range map[string]struct{ line, want string }{
		"a missing read-only source": {"-v " + gone + ":/opt/a:ro", gone},
		"a missing mount source":     {"--mount type=bind,src=" + gone + ",dst=/opt/a,ro", gone},
		"not a mount":                {"--privileged", "cannot judge"},
		"a relative source":          {"-v ./x:/opt/a", "not an absolute host path"},
	} {
		r.extraFile(t, c.line+"\n")
		code := r.cmd().ExtraMounts(context.Background(), nil)
		if code == term.ExitOK || r.out.Len() != 0 {
			t.Errorf("%s: code %d, stdout %q", name, code, r.out.String())
		}
		if got := r.err.String(); !strings.Contains(got, c.want) || !strings.Contains(got, "extra-mounts") {
			t.Errorf("%s: stderr %q, want %q and the file", name, got, c.want)
		}
	}
}
