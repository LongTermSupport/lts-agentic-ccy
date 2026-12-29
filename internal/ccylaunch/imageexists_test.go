package ccylaunch

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// imageRun is --image-exists ENGINE claude-yolo:latest, the inspect answering res, or failing to
// start with err.
func imageRun(t *testing.T, kind string, res execx.Result, err error) *run {
	t.Helper()
	r := newRun(install(t), imageExistsFlag, kind, "claude-yolo:latest")
	r.runner.OnFunc([]string{kind, "image", "inspect"}, func(execx.Cmd) (execx.Result, error) { return res, err })
	return r
}

// answered asserts exit 0, the answer on stdout and nothing on stderr.
func answered(t *testing.T, r *run, want string) {
	t.Helper()
	if code := r.start(t); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.stderr)
	}
	if got := r.stdout.String(); got != want+"\n" || r.stderr.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q, want %q and silence", got, r.stderr, want)
	}
}

func TestAnImageTheEngineHasIsYes(t *testing.T) {
	t.Parallel()

	answered(t, imageRun(t, "podman", execx.Result{Stdout: []byte("sha256:abc\n")}, nil), "yes")
}

func TestAnImageTheEngineSaysItDoesNotHaveIsNo(t *testing.T) {
	t.Parallel()

	for kind, words := range map[string]string{
		"podman": "Error: claude-yolo:latest: image not known\n",
		"docker": "Error response from daemon: No such image: claude-yolo:latest\n",
	} {
		t.Run(kind, func(t *testing.T) {
			r := imageRun(t, kind, execx.Result{ExitCode: 1, Stderr: []byte(words)}, nil)
			answered(t, r, "no")
		})
	}
}

// The bash took every non-zero inspect for "no image", and built or ran on that (issue 250).
func TestAnInspectThatFailedIsNeverNoImage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		res  execx.Result
		err  error
		word string
	}{
		{"engine did not start", execx.Result{}, errors.New("exec: podman: permission denied"), "permission denied"},
		{"engine busy", execx.Result{ExitCode: 125, Stderr: []byte("Error: database is locked\n")}, nil, "database is locked"},
		{"daemon stopped", execx.Result{ExitCode: 1, Stderr: []byte("Cannot connect to the Docker daemon\n")}, nil, "Cannot connect"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := imageRun(t, "podman", tc.res, tc.err)
			said(t, r, term.ExitFailure, "claude-yolo:latest", "could not be asked", tc.word)
		})
	}
}

func TestImageExistsRefusesWhatItCannotAsk(t *testing.T) {
	t.Parallel()

	r := newRun(install(t), imageExistsFlag, "lxc", "claude-yolo:latest")
	said(t, r, term.ExitFailure, "could not be asked", "lxc")
	if len(r.runner.Calls()) != 0 {
		t.Fatal("an unknown engine ran something")
	}
	for _, args := range [][]string{{imageExistsFlag}, {imageExistsFlag, "podman"}, {imageExistsFlag, "podman", "i", "x"}} {
		u := newRun(install(t), args...)
		if code := u.start(t); code != term.ExitUsage {
			t.Fatalf("%q: exit %d, stderr %q", args, code, u.stderr)
		}
	}
}

func TestImageExistsIsAnsweredUnderLegacy(t *testing.T) {
	t.Parallel()

	r := imageRun(t, "podman", execx.Result{}, nil).env(LegacyEnv + "=1")
	answered(t, r, "yes")
}
