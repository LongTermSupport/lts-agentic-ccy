package engine

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylimits"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Job is one container run whose output streams as it is made and whose exit status is the
// container's own (E16): a CI job's run.
type Job struct {
	Secrets []execx.Secret // handed by name, never in argv
	Stdout  io.Writer
	Stderr  io.Writer
	Flags   []string // engine flags after the limit set and --pull=never
	Image   string
	Args    []string // the container's command
}

// RunJob is `run --rm LIMITS --pull=never FLAGS IMAGE ARGS...` (E16, E14). The container's exit
// status is returned as it is, nil error: ccy's own status is the job's. A missing image is
// ErrNoImage; a failure to start the engine at all is an error.
func (e Engine) RunJob(ctx context.Context, lim ccylimits.Limits, j Job) (int, error) {
	argv := append(lim.Run(append([]string{"--pull=never"}, j.Flags...)...), j.Image)
	argv = append(argv, j.Args...)

	if err := e.requireRootless(ctx, argv); err != nil {
		return 0, err
	}

	c := e.cmd(argv...)
	c.Secrets, c.Stdout, c.Stderr = j.Secrets, j.Stdout, j.Stderr

	res, err := e.runner.Run(ctx, c)
	if err == nil {
		return res.ExitCode, nil
	}

	exit, ok := errors.AsType[*execx.ExitError](err)
	if !ok || exit == nil {
		return 0, err
	}

	if exit.Code == engineFailed && missingImage(res.Stderr) {
		return 0, fmt.Errorf("%s: %w", j.Image, ErrNoImage)
	}

	return exit.Code, nil
}

// RequireRootless is the posture gate on its own, for a step that runs something other than the
// engine (a compose tool) and must not run before the engine is known rootless (E15, E16).
func (e Engine) RequireRootless(ctx context.Context) error {
	return e.requireRootless(ctx, []string{"run"})
}
