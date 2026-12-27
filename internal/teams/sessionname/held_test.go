package sessionname

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// heldServer lists fakeServer's sessions, of which those in held are over (issue 363).
type heldServer struct {
	fakeServer
	held   []string
	closed *[]string
}

func (s heldServer) DeadSessions(context.Context) (map[string]bool, error) {
	over := map[string]bool{}
	for _, name := range s.held {
		over[name] = true
	}
	return over, nil
}

func (s heldServer) CapturePane(context.Context, string, bool) (string, error) {
	return "the start was refused\n", nil
}

func (s heldServer) KillSession(_ context.Context, name string) error {
	*s.closed = append(*s.closed, name)
	return nil
}

// A session held at a failed start is not there: its name is the next start's, which closes it
// first, since tmux refuses a second session of one name. A held session whose name is not the
// one chosen is left as it is.
func TestAHeldSessionSkipsNoNumber(t *testing.T) {
	for _, tc := range []struct {
		what        string
		names, held []string
		want        string
		closed      []string
	}{
		{"the first name is held", []string{"cc-proj"}, []string{"cc-proj"}, "cc-proj\n", []string{"cc-proj"}},
		{"the second is held", []string{"cc-proj", "cc-proj-2"}, []string{"cc-proj-2"}, "cc-proj-2\n", []string{"cc-proj-2"}},
		{"another number is held", []string{"cc-proj-3"}, []string{"cc-proj-3"}, "cc-proj\n", nil},
	} {
		var closed []string
		var out, errOut bytes.Buffer
		server := heldServer{fakeServer: fakeServer{names: tc.names}, held: tc.held, closed: &closed}
		code := Command{Server: server, Records: fakeRecords{}.read, Stdout: &out, Stderr: &errOut}.
			Run(t.Context(), []string{"cc", "proj", "", here})
		if code != term.ExitOK || out.String() != tc.want || !slices.Equal(closed, tc.closed) {
			t.Errorf("%s: exit %d out %q closed %v err %q, want %q closed %v", tc.what, code, out.String(), closed, errOut.String(), tc.want, tc.closed)
		}
		if len(tc.closed) > 0 && !strings.Contains(errOut.String(), "the start was refused") {
			t.Errorf("%s: the held pane's last lines were not said: %q", tc.what, errOut.String())
		}
	}
}
