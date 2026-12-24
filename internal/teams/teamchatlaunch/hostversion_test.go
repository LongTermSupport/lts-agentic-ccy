package teamchatlaunch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Host cc starts the teamchat on the host's PATH, which an update of ccy alone leaves behind:
// one older than the floor is refused before a seat is taken, naming the fix (issue 264).
func TestCCRunRefusesAHostTeamchatOlderThanTheFloor(t *testing.T) {
	for name, c := range map[string]struct {
		out  string
		err  error
		want string
	}{
		"older patch":   {out: "v0.1.67 abc\n", want: "v0.1.67"},
		"older minor":   {out: "v0.0.99 abc\n", want: "v0.0.99"},
		"not a version": {out: "teamchat thing\n", want: "teamchat thing"},
		"no answer":     {out: "", want: "answered nothing"},
		"cannot run":    {err: errors.New("not found on PATH"), want: "not found on PATH"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			w.verbs.HostTeamchat = func(context.Context) (string, error) { return c.out, c.err }
			if code := w.ccRun("cc-s1", "1@alpha", "false"); code == term.ExitOK {
				t.Fatal("started")
			}
			if len(w.taker.took) != 0 || len(w.fg.cmds) != 0 {
				t.Fatalf("took %+v, started %+v", w.taker.took, w.fg.cmds)
			}
			for _, want := range []string{c.want, MinHostTeamchat, "play-teamchat.yml"} {
				if !strings.Contains(w.err.String(), want) {
					t.Errorf("%q lacks %q", w.err.String(), want)
				}
			}
		})
	}
}

// The floor itself and anything newer start; a build that was given no release tag cannot be
// compared, so it starts and says so.
func TestCCRunStartsAHostTeamchatAtOrAboveTheFloor(t *testing.T) {
	for name, c := range map[string]struct{ out, says string }{
		"the floor":   {out: MinHostTeamchat + " abc\n"},
		"newer major": {out: "v1.0.0 abc\n"},
		"no tag":      {out: "devel abc\n", says: "cannot be compared"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			w.verbs.HostTeamchat = func(context.Context) (string, error) { return c.out, nil }
			if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
				t.Fatalf("exit %d: %s", code, w.err)
			}
			if c.says != "" && !strings.Contains(w.err.String(), c.says) {
				t.Errorf("%q lacks %q", w.err.String(), c.says)
			}
		})
	}
}
