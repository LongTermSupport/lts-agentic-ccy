package offerrow_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/offerrow"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type server struct {
	held map[string]bool
	err  error
}

func (s server) DeadSessions(context.Context) (map[string]bool, error) { return s.held, s.err }

func run(s server, args ...string) (term.ExitCode, string, string) {
	var out, errOut strings.Builder
	code := offerrow.Command{Server: s, Home: "/home/u", Stdout: &out, Stderr: &errOut}.Run(context.Background(), args)
	return code, strings.Join(strings.Fields(out.String()), " "), errOut.String()
}

func TestARowIsNameStateAndDirectory(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a row is name, state, directory", []string{"ccy-app", "0", "/home/u/code/p"}, "ccy-app detached ~/code/p"},
		{"an extra column sits before the directory", []string{"ccy-app", "0", "/home/u/code/p", "seats 1@a"}, "ccy-app detached seats 1@a ~/code/p"},
		{"an attached session says open elsewhere", []string{"ccy-app", "1", "/home/u/code/p"}, "ccy-app open elsewhere ~/code/p"},
		{"a directory outside home is whole", []string{"ccy-app", "0", "/srv/p"}, "ccy-app detached /srv/p"},
	} {
		if code, out, errOut := run(server{}, c.args...); code != term.ExitOK || out != c.want {
			t.Errorf("%s: exit %d out %q err %q, want %q", c.name, code, out, errOut, c.want)
		}
	}
}

// The columns line up under one another in the menu, so their widths are part of the row.
func TestARowIsPaddedIntoColumns(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	code := offerrow.Command{Server: server{}, Home: "/home/u", Stdout: &out, Stderr: &errOut}.
		Run(context.Background(), []string{"ccy-app", "0", "/home/u/p", "seats 1@a"})
	want := "ccy-app" + strings.Repeat(" ", 23) + "detached" + strings.Repeat(" ", 9) + "seats 1@a" + strings.Repeat(" ", 15) + "~/p\n"
	if code != term.ExitOK || out.String() != want {
		t.Errorf("exit %d out %q err %q, want %q", code, out.String(), errOut.String(), want)
	}
}

func TestAHeldSessionReadsNotStarted(t *testing.T) {
	t.Parallel()
	held := server{held: map[string]bool{"ccy-app": true}}
	if code, out, errOut := run(held, "ccy-app", "0", "/srv/p"); code != term.ExitOK || out != "ccy-app not started /srv/p" {
		t.Errorf("held: exit %d out %q err %q", code, out, errOut)
	}
}

func TestARowThatCannotBeJudgedIsNotPrinted(t *testing.T) {
	t.Parallel()
	code, out, errOut := run(server{err: errors.New("tmux said no")}, "ccy-app", "0", "/srv/p")
	if code != term.ExitFailure || out != "" || !strings.Contains(errOut, "tmux said no") {
		t.Errorf("unreadable: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, _ := run(server{}, "ccy-app", "0"); code != term.ExitUsage || out != "" {
		t.Errorf("too few arguments: exit %d out %q", code, out)
	}
}
