// Package restartvm plans the one unattended command that restarts a dev VM hosting Claude
// sessions: it winds down and compacts every session, reboots, restores and verifies them, and
// reports one row each. Everything here is pure: the inventory comes in, a plan or its blockers go
// out, so a dry run prints exactly what the run path executes.
package restartvm

import (
	"fmt"
	"strings"
)

// Kind is where a session runs.
type Kind string

const (
	// Container is a ccy session in a container.
	Container Kind = "container"
	// LXC is a session inside an LXC guest.
	LXC Kind = "lxc"
)

// Screen is what a session's terminal showed when it was looked at, without typing into it.
type Screen int

const (
	// ScreenReady is an idle prompt: the session can be compacted now.
	ScreenReady Screen = iota
	// ScreenBusy is a turn running.
	ScreenBusy
	// ScreenTyped is text typed into the box and not sent, which is never typed over.
	ScreenTyped
	// ScreenNotDrawn is a prompt that is not drawn yet.
	ScreenNotDrawn
	// ScreenUnreadable is a screen that could not be read at all.
	ScreenUnreadable
)

// Record is the state of a session's saved record, which the restore brings the session back from.
type Record int

const (
	// RecordOK is a record that reads.
	RecordOK Record = iota
	// RecordMissing is no record: nothing restores the session.
	RecordMissing
	// RecordUnreadable is a record that exists and could not be read.
	RecordUnreadable
)

// Session is one entry of the inventory, as read without changing anything.
type Session struct {
	ID     string
	Kind   Kind
	Screen Screen
	Record Record
	// RestoreRefusal is why the restore would not bring the session back, in the restore's own
	// words (an expired or exhausted token, a missing credential, an unusable engine), or "" when
	// it would. It is the restore's own judgement, so the preflight cannot pass what the restore
	// would refuse.
	RestoreRefusal string
}

// Blocker is one reason the run must not start, named by its session.
type Blocker struct {
	Session string
	Reason  string
}

// Step is one stage of the run, in the order the run executes them.
type Step int

const (
	// StepWindDown compacts every session and leaves it running.
	StepWindDown Step = iota
	// StepBarrier stops the run unless every session compacted: the reboot is unreachable past it.
	StepBarrier
	// StepReboot reboots the machine.
	StepReboot
	// StepRestore brings every recorded session back.
	StepRestore
	// StepSetGoing sets every restored session going.
	StepSetGoing
	// StepVerify checks every restored session.
	StepVerify
)

var stepNames = map[Step]string{
	StepWindDown: "wind-down",
	StepBarrier:  "barrier",
	StepReboot:   "reboot",
	StepRestore:  "restore",
	StepSetGoing: "set-going",
	StepVerify:   "verify",
}

// String is the step's name, or step(N) for a value that is no step.
func (s Step) String() string {
	if name, ok := stepNames[s]; ok {
		return name
	}
	return fmt.Sprintf("step(%d)", int(s))
}

// Planned is the preflight's verdict: the blockers, or the steps to run when there are none.
type Planned struct {
	Sessions []Session
	Blockers []Blocker
	Steps    []Step
}

// Plan judges the inventory. Any blocker stops the run before its first step, so Steps is empty
// whenever Blockers is not; an empty inventory has nothing to restart and plans nothing.
func Plan(sessions []Session) Planned {
	p := Planned{Sessions: sessions}
	seen := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		// One id is one session everywhere after this: the winders, the barrier and the kept
		// state are keyed by it, so a second session under it would be counted as the first.
		if seen[s.ID] {
			p.Blockers = append(p.Blockers, Blocker{Session: s.ID, Reason: "more than one session has this name, so the run could not tell them apart"})
		}
		seen[s.ID] = true
		p.Blockers = append(p.Blockers, blockersOf(s)...)
	}
	if len(sessions) == 0 || len(p.Blockers) > 0 {
		return p
	}
	p.Steps = []Step{StepWindDown, StepBarrier, StepReboot, StepRestore, StepSetGoing, StepVerify}
	return p
}

// blockersOf is every reason one session cannot be wound down, restored or kept going.
func blockersOf(s Session) []Blocker {
	var reasons []string
	switch s.Screen {
	case ScreenReady:
	case ScreenBusy:
		reasons = append(reasons, "its turn is running, and an unattended restart never interrupts one")
	case ScreenTyped:
		reasons = append(reasons, "unsent text is in its box, which is never typed over")
	case ScreenNotDrawn:
		reasons = append(reasons, "its prompt is not drawn yet")
	case ScreenUnreadable:
		reasons = append(reasons, "its screen could not be read")
	}
	switch s.Record {
	case RecordOK:
	case RecordMissing:
		reasons = append(reasons, "it has no session record, so no restore brings it back")
	case RecordUnreadable:
		reasons = append(reasons, "its session record could not be read")
	}
	if s.RestoreRefusal != "" && s.Kind == LXC {
		reasons = append(reasons, "the guest would not wind down: "+s.RestoreRefusal)
	} else if s.RestoreRefusal != "" {
		reasons = append(reasons, "the restore would not restore it: "+s.RestoreRefusal)
	}
	out := make([]Blocker, 0, len(reasons))
	for _, r := range reasons {
		out = append(out, Blocker{Session: s.ID, Reason: r})
	}
	return out
}

// Render is the plan as text: the blockers, one per line, or the steps in order. Session ids only.
func (p Planned) Render() string {
	var b strings.Builder
	switch {
	case len(p.Sessions) == 0:
		b.WriteString("No session to restart.\n")
	case len(p.Blockers) > 0:
		for _, bl := range p.Blockers {
			fmt.Fprintf(&b, "BLOCKED %s: %s\n", bl.Session, bl.Reason)
		}
		b.WriteString("Nothing was changed: the run starts only when no session is blocked.\n")
	default:
		fmt.Fprintf(&b, "Plan for %d session(s):\n", len(p.Sessions))
		for i, s := range p.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s)
		}
	}
	return b.String()
}
