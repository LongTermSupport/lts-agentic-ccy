package sessions

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// verifyWait is how long the post-boot verify polls for the restore to settle, in a container's
// own verb and in a guest's alike.
const verifyWait = 120 * time.Second

var verifyWaitSeconds = strconv.Itoa(int(verifyWait / time.Second))

// liveStages are restart-vm's post-boot stages over this command's own verbs: each is the verb the
// boot unit runs, never a second implementation of it.
type liveStages struct{ app *App }

// ranVerb is what one verb printed to stdout and stderr, and how it exited.
type ranVerb struct {
	stdout string
	stderr string
	code   term.ExitCode
}

// RestoreAll restores each session on its own, so one that cannot start is named with its own
// reason and does not hide the others.
func (s *liveStages) RestoreAll(ctx context.Context, sessions []string) []restartvm.Outcome {
	out := make([]restartvm.Outcome, len(sessions))
	for i, name := range sessions {
		out[i] = restartvm.Outcome{Session: name, OK: true}
		if err := s.app.restoreSessions(ctx, false, []string{name}); err != nil {
			out[i] = restartvm.Outcome{Session: name, Reason: err.Error()}
		}
	}
	return out
}

// SetGoing runs set-going once for the boot's manifest, as it always runs, and reads from what it
// said which sessions it left untouched as a fault.
func (s *liveStages) SetGoing(ctx context.Context, sessions []string) []restartvm.Outcome {
	ran := s.app.captured(func(sub *App) term.ExitCode { return sub.setGoing(ctx, nil) })
	return goingOutcomes(sessions, ran.stderr, ran.code)
}

// Verify asks each declared guest its own verify and runs verify-restore for the other sessions,
// reading one outcome per session. Sessions it cannot place, because the guest declaration cannot
// be read, are all reported failed: none is passed on a guess.
func (s *liveStages) Verify(ctx context.Context, sessions []string) []restartvm.Outcome {
	contract, err := s.app.guestContract()
	if err != nil {
		out := make([]restartvm.Outcome, len(sessions))
		for i, name := range sessions {
			out[i] = restartvm.Outcome{Session: name, Reason: err.Error()}
		}
		return out
	}
	guests, others := contract.Split(sessions)
	out := contract.Verify(ctx, guests)
	if len(others) == 0 {
		return out
	}
	ran := s.app.captured(func(sub *App) term.ExitCode {
		return sub.verifyRestore(ctx, []string{"--wait", verifyWaitSeconds})
	})
	return append(out, verifyOutcomes(ran.stdout, others)...)
}

// captured runs one verb on a copy of the app whose output is kept.
func (a *App) captured(run func(*App) term.ExitCode) ranVerb {
	var out, said bytes.Buffer
	sub := *a
	sub.Stdout, sub.Stderr = &out, &said
	sub.Term = &term.Term{Err: &said, IsTerminal: a.IsTerminal, Getenv: a.Getenv}
	code := run(&sub)
	return ranVerb{stdout: out.String(), stderr: said.String(), code: code}
}

// verifyOutcomes reads verify-restore's "<name> <WORD> <why>" lines: only the exact word OK passes
// a session, and a session with no line is left out, which the table reports as no answer.
func verifyOutcomes(out string, sessions []string) []restartvm.Outcome {
	wanted := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		wanted[s] = true
	}
	byName := map[string]restartvm.Outcome{}
	for line := range strings.SplitSeq(out, "\n") {
		words := strings.Fields(line)
		if len(words) < 2 || !wanted[words[0]] {
			continue
		}
		rest := strings.Join(words[1:], " ")
		o := restartvm.Outcome{Session: words[0], OK: rest == "OK"}
		if !o.OK {
			o.Reason = rest
		}
		byName[words[0]] = o
	}
	var outcomes []restartvm.Outcome
	for _, s := range sessions {
		if o, answered := byName[s]; answered {
			outcomes = append(outcomes, o)
		}
	}
	return outcomes
}

// goingFaults reads set-going's stderr for the sessions it left untouched as a fault, each with
// its reason: "left <name> untouched: <reason>". One left alone as expected (a person has it) is
// not a fault.
func goingFaults(said string) map[string]string {
	faults := map[string]string{}
	for line := range strings.SplitSeq(said, "\n") {
		rest, left := strings.CutPrefix(strings.TrimSpace(line), "left ")
		if !left {
			continue
		}
		name, reason, faulted := strings.Cut(rest, " untouched: ")
		if faulted {
			faults[name] = reason
		}
	}
	return faults
}

// goingOutcomes is one outcome per session for a set-going run: the run's own named faults, or,
// when it failed and named none of these sessions, every session failed with its exit code, so a
// failure is never read as a pass.
func goingOutcomes(sessions []string, said string, code term.ExitCode) []restartvm.Outcome {
	faults := goingFaults(said)
	named := false
	for _, s := range sessions {
		if _, bad := faults[s]; bad {
			named = true
		}
	}
	out := make([]restartvm.Outcome, len(sessions))
	for i, s := range sessions {
		out[i] = restartvm.Outcome{Session: s, OK: true}
		why, bad := faults[s]
		switch {
		case bad:
			out[i] = restartvm.Outcome{Session: s, Reason: why}
		case code != term.ExitOK && !named:
			out[i] = restartvm.Outcome{Session: s, Reason: fmt.Sprintf("set-going exited %d without naming it; see its report", int(code))}
		}
	}
	return out
}
