// Package proc is the QA module's runner, as much of it as the rule reads.
package proc

type Result struct {
	Stdout   string
	Code     int
	TimedOut bool
	Leftover bool
}

func (r Result) CutShort() error { return nil }

// The runner's own package builds the Result and is not judged.
func exit(r Result) int { return r.Code }
