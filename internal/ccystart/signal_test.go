package ccystart

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Only python's own exit 1 says the file does not parse; a probe that ended any other way judged
// nothing, and its cause is what is said.
func TestASupervisorProbeThatJudgedNothingSaysItsCause(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		ended *execx.ExitError
		cause string
	}{
		"a signal":       {&execx.ExitError{Name: "python3", Code: -1, Signal: syscall.SIGKILL}, "SIGKILL"},
		"another status": {&execx.ExitError{Name: "python3", Code: 127}, "127"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			r := &execx.Fake{}
			r.OnFunc([]string{"python3"}, func(execx.Cmd) (execx.Result, error) { return execx.Result{}, tc.ended })

			var stderr bytes.Buffer

			env := with()
			code := Start(context.Background(), Session{
				Env: func(k string) (string, bool) {
					v, ok := env[k]

					return v, ok
				},
				Args:     []string{"claude"},
				Paths:    f.paths,
				Stderr:   &stderr,
				Runner:   r,
				Execer:   &execx.Fake{},
				LookPath: noServers,
			})

			said := strings.ReplaceAll(stderr.String(), filepath.Clean(f.dir), "")
			if code == 0 || strings.Contains(said, "does not parse") || !strings.Contains(said, tc.cause) {
				t.Errorf("status %d, said %q", code, said)
			}
		})
	}
}
