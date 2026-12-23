package verdictstatus

import "github.com/LongTermSupport/lts-agentic-go-kit/execx"

const timedOut = -1

const notStarted = -1 << 16

// inBand puts its own verdicts where the child's status goes: a signal 1 reads as timed out.
func inBand(e *execx.ExitError, late, started bool) (string, int, error) {
	if late {
		return "", timedOut, nil // want `project_verdict_in_child_status`
	}
	if !started {
		return "", notStarted, nil // want `project_verdict_in_child_status`
	}
	if e.Signal != 0 {
		return "out", -e.Signal, nil
	}
	return "out", e.Code, nil
}

func literal(e *execx.ExitError, late bool) int {
	if late {
		return -1 // want `project_verdict_in_child_status`
	}
	return e.Code
}

type outcome struct {
	status   int
	timedOut bool
}

// apart keeps the verdict in its own field, so the status is only ever the child's.
func apart(e *execx.ExitError, late bool) (outcome, error) {
	if late {
		return outcome{timedOut: true}, nil
	}
	return outcome{status: e.Code}, nil
}

// ownStatus is a program's own exit status beside a child's: not negative, so no rule of this.
func ownStatus(e *execx.ExitError, late bool) int {
	const failed = 1
	if late {
		return failed
	}
	return e.Code
}

type process struct{}

func (process) ExitCode() int { return 0 }

func method(p process, late bool) int {
	if late {
		return -1 // want `project_verdict_in_child_status`
	}
	return p.ExitCode()
}

// A function literal has returns of its own: its negative sits beside no status of the outer one,
// and the outer function's sits beside none of the literal's.
func literalApart(e *execx.ExitError, late bool) int {
	unrelated := func() int { return -1 }
	if late {
		return unrelated()
	}
	return e.Code
}

func inLiteral(e *execx.ExitError) func(bool) int {
	return func(late bool) int {
		if late {
			return -1 // want `project_verdict_in_child_status`
		}
		return e.Code
	}
}

type reply struct{ Code int }

// otherCode is a Code that is no command's status.
func otherCode(r reply, late bool) int {
	if late {
		return -1
	}
	return r.Code
}

// noChild returns negative numbers that sit beside no child status.
func noChild(late bool) int {
	if late {
		return -1
	}
	return 0
}
