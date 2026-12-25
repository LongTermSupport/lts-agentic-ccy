package ccylaunch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// declare writes the project's CI declarations under .claude/ccy of the job's checkout.
func declare(t *testing.T, r *run, files map[string]string) {
	t.Helper()

	dir := filepath.Join(r.front.Dir, ".claude", "ccy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// composeCalls are the runs of the compose tool, as its argument words after the program.
func composeCalls(r *run) [][]string {
	var out [][]string

	for _, c := range r.runner.Calls() {
		if c.Name == "podman-compose" {
			out = append(out, c.Args)
		}
	}

	return out
}

func composed(t *testing.T, psOut string) *run {
	t.Helper()

	r := ciRun(t, "--prompt", "p")
	declare(t, r, map[string]string{ciComposeFile: "services: {}\n", ciNetworkFile: "app-net\n"})
	r.runner.On([]string{"podman-compose"}, execx.Result{})
	r.runner.OnFunc([]string{"podman-compose"}, func(c execx.Cmd) (execx.Result, error) {
		if slices.Contains(c.Args, "ps") {
			return execx.Result{Stdout: []byte(psOut)}, nil
		}

		return execx.Result{}, nil
	})
	r.runner.On([]string{"podman", "network", "ls"}, execx.Result{Stdout: []byte("podman\napp-net\n")})

	return r
}

func TestDeclaredServicesAreStartedBeforeTheRunAndTornDownAfterIt(t *testing.T) {
	t.Parallel()

	r := composed(t, "")
	r.job(3, helpWithFlg)

	if code := r.start(t); code != 3 {
		t.Fatalf("exit %d, want the job's 3; stderr %q", code, r.stderr)
	}

	calls := composeCalls(r)
	if len(calls) != 3 || !slices.Contains(calls[1], "up") || !slices.Contains(calls[2], "down") {
		t.Fatalf("compose calls %q: want ps, up, down", calls)
	}

	if args := jobCall(t, r).Args; !slices.Contains(args, "--network") || !slices.Contains(args, "app-net") {
		t.Fatalf("the job is not on the network: %q", args)
	}
}

func TestServicesAlreadyRunningAreNeverTornDown(t *testing.T) {
	t.Parallel()

	r := composed(t, "abc123\n")

	if code := r.start(t); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.stderr)
	}

	for _, c := range composeCalls(r) {
		if slices.Contains(c, "up") || slices.Contains(c, "down") {
			t.Fatalf("services CI did not start were touched: %q", c)
		}
	}
}

func TestAFailedTeardownIsReportedAndNeverMasksTheJobsStatus(t *testing.T) {
	t.Parallel()

	r := composed(t, "")
	r.job(5, helpWithFlg)
	r.runner.OnFunc([]string{"podman-compose"}, func(c execx.Cmd) (execx.Result, error) {
		if slices.Contains(c.Args, "down") {
			return execx.Result{ExitCode: 1, Stderr: []byte("boom\n")}, &execx.ExitError{Name: "podman-compose", Code: 1}
		}

		return execx.Result{}, nil
	})

	if code := r.start(t); code != 5 {
		t.Fatalf("exit %d, want the job's 5", code)
	}

	if !strings.Contains(r.stderr.String(), "teardown") {
		t.Fatalf("stderr %q does not report the failed teardown", r.stderr)
	}
}

func TestComposeFailuresStopTheJobAndTearDownWhatStarted(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		files map[string]string
		mut   func(*run)
		word  string
	}{
		"no network declared": {map[string]string{ciComposeFile: "x"}, func(*run) {}, ciNetworkFile},
		"network absent": {nil, func(r *run) {
			r.runner.On([]string{"podman", "network", "ls"}, execx.Result{Stdout: []byte("podman\n")})
		}, "app-net"},
		"up fails": {nil, func(r *run) {
			r.runner.OnFunc([]string{"podman-compose"}, func(c execx.Cmd) (execx.Result, error) {
				if slices.Contains(c.Args, "up") {
					return execx.Result{}, errors.New("up failed")
				}

				return execx.Result{}, nil
			})
		}, "up failed"},
		"no compose tool": {nil, func(r *run) {
			r.front.LookPath = func(n string) (string, error) {
				if n == "podman-compose" {
					return "", errors.New("absent")
				}

				return "/usr/bin/" + n, nil
			}
		}, "podman-compose"},
	} {
		t.Run(name, func(t *testing.T) { composeRefused(t, tc.files, tc.mut, tc.word) })
	}
}

// composeRefused runs a job whose declared services fail as mut makes them, and asserts it is
// refused naming word, with no job run.
func composeRefused(t *testing.T, files map[string]string, mut func(*run), word string) {
	t.Helper()

	r := composed(t, "")
	if files != nil {
		r = ciRun(t, "--prompt", "p")
		declare(t, r, files)
	}

	mut(r)

	if code := r.start(t); code == term.ExitOK {
		t.Fatalf("a compose failure was exit 0; stderr %q", r.stderr)
	}

	if !strings.Contains(r.stderr.String(), word) {
		t.Fatalf("stderr %q does not say %q", r.stderr, word)
	}

	for _, c := range beyondPosture(r.runner) {
		if isJob(c) {
			t.Fatal("the job ran after a compose failure")
		}
	}
}
