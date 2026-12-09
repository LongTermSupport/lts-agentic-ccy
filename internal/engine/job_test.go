package engine

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A job's run streams to the writers it is given and its exit status is the container's own.
func TestRunJobStreamsAndReturnsTheContainersStatus(t *testing.T) {
	ctx := context.Background()
	e, f := engineOn(t, Podman)
	f.On([]string{"podman", "run"}, execx.Result{ExitCode: 7})

	var out, errOut bytes.Buffer

	secret, err := execx.NewSecret("CLAUDE_CODE_OAUTH_TOKEN", "placeholder-value")
	if err != nil {
		t.Fatal(err)
	}

	code, err := e.RunJob(ctx, small, Job{
		Secrets: []execx.Secret{secret}, Stdout: &out, Stderr: &errOut,
		Flags: []string{"-i", "--name", "job-A"}, Image: "img", Args: []string{"claude", "-p", "x"},
	})
	if err != nil || code != 7 {
		t.Fatalf("RunJob = %d, %v; want 7, nil", code, err)
	}

	c := beyondPosture(f)[0]
	want := []string{
		"run", "--rm", "--cgroup-parent", "agents.slice", "--pids-limit", "512", "--memory", "8192m",
		"--memory-reservation", "6144m", "--pull=never", "-i", "--name", "job-A", "img", "claude", "-p", "x",
	}

	if !slices.Equal(c.Args, want) {
		t.Fatalf("ran %q, want %q", c.Args, want)
	}

	if c.Stdout != &out || c.Stderr != &errOut || len(c.Secrets) != 1 {
		t.Fatalf("the run does not stream to the given writers with the secret by name: %+v", c)
	}
}

func TestRunJobZeroStatusAndMissingImage(t *testing.T) {
	ctx := context.Background()
	e, f := engineOn(t, Podman)
	f.On([]string{"podman", "run"}, execx.Result{})

	if code, err := e.RunJob(ctx, small, Job{Image: "img"}); err != nil || code != 0 {
		t.Fatalf("RunJob = %d, %v; want 0, nil", code, err)
	}

	f.On([]string{"podman", "run"}, execx.Result{ExitCode: 125, Stderr: []byte("Error: img: image not known\n")})

	if _, err := e.RunJob(ctx, small, Job{Image: "img"}); !errors.Is(err, ErrNoImage) {
		t.Fatalf("a missing image = %v, want ErrNoImage", err)
	}
}

func TestRequireRootlessSaysTheEnginesPosture(t *testing.T) {
	e := engineOf(t, Podman)
	if err := e.RequireRootless(context.Background()); err != nil {
		t.Fatalf("a rootless engine = %v", err)
	}
}
