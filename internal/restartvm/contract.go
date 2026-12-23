package restartvm

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Contract is what the host asks of a guest's own session tool: `wind-down [--wait S]
// [--dry-run]` and `verify [--wait S]`, answered by exit code (0 done; 1 not finished, failed or
// no record; 2 usage) and, for verify, by one OK or DEAD line a seat. Nothing else of what a
// guest prints is read, so the guest's tool may change its wording without the host noticing.
type Contract struct {
	Run execx.Runner
	// Guests are the declared ones; a name not among them is never reached.
	Guests []Guest
	// Command is the session tool's name inside the guest.
	Command string
	// Wait and VerifyWait are the deadlines handed to wind-down and verify.
	Wait       time.Duration
	VerifyWait time.Duration
}

// answer is one run of the contract inside a guest: either the guest's exit code and words, or
// the fault that kept the command from running (no such tool, a refused connection).
type answer struct {
	Code   int
	Stdout string
	Stderr string
	Fault  error
}

func (c Contract) guest(name string) (Guest, bool) {
	for _, g := range c.Guests {
		if g.Name == name {
			return g, true
		}
	}
	return Guest{}, false
}

// Split separates the ids of declared guests from every other session's, each in the order
// given: the post-boot stages ask a guest its own contract and a container the host's verbs.
func (c Contract) Split(ids []string) (guests, others []string) {
	for _, id := range ids {
		if _, ok := c.guest(id); ok {
			guests = append(guests, id)
		} else {
			others = append(others, id)
		}
	}
	return guests, others
}

func (c Contract) ask(ctx context.Context, g Guest, args ...string) answer {
	if err := ctx.Err(); err != nil {
		return answer{Fault: err}
	}
	res, err := c.Run.Run(ctx, g.Command(append([]string{c.Command}, args...)))
	switch {
	case err == nil:
		return answer{Stdout: string(res.Stdout), Stderr: string(res.Stderr)}
	case execx.ExitedNonZero(err):
		return answer{Code: res.ExitCode, Stdout: string(res.Stdout), Stderr: string(res.Stderr)}
	default:
		return answer{Fault: err}
	}
}

// why is the guest's own first line of complaint, or the exit code when it said nothing.
func (a answer) why(g Guest) string {
	if a.Fault != nil {
		return fmt.Sprintf("guest %s could not be reached: %v", g.Name, a.Fault)
	}
	for _, line := range strings.Split(a.Stderr, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return fmt.Sprintf("guest %s: %s", g.Name, line)
		}
	}
	return fmt.Sprintf("guest %s: its wind-down contract exited %d with no reason", g.Name, a.Code)
}

func seconds(d time.Duration) string { return strconv.Itoa(int(d.Seconds())) }

// CompactAll winds each named guest down, one at a time and in the order given, and answers
// every one. Only exit 0 is compacted; an undeclared guest is never reached.
func (c Contract) CompactAll(ctx context.Context, ids []string) []Result {
	results := make([]Result, 0, len(ids))
	for _, id := range ids {
		g, ok := c.guest(id)
		if !ok {
			results = append(results, Result{Session: id, Reason: "guest " + id + " is not declared, so it was not reached"})
			continue
		}
		a := c.ask(ctx, g, "wind-down", "--wait", seconds(c.Wait))
		if a.Fault == nil && a.Code == 0 {
			results = append(results, Result{Session: id, Compacted: true})
			continue
		}
		results = append(results, Result{Session: id, Reason: a.why(g)})
	}
	return results
}

// Probe is the guest as the plan judges it before anything changes: its dry-run wind-down
// answers 0 when it would do all it is asked. A guest that refuses, or has no contract to
// answer, carries the reason as a refusal, which blocks the run.
func (c Contract) Probe(ctx context.Context, g Guest) Session {
	s := Session{ID: g.Name, Kind: LXC, Screen: ScreenReady, Record: RecordOK}
	if a := c.ask(ctx, g, "wind-down", "--dry-run"); a.Fault != nil || a.Code != 0 {
		s.RestoreRefusal = a.why(g)
	}
	return s
}

// Verify asks each guest whether its seats are alive. A guest is well only when it exits 0,
// names at least one seat and names none DEAD.
func (c Contract) Verify(ctx context.Context, ids []string) []Outcome {
	out := make([]Outcome, 0, len(ids))
	for _, id := range ids {
		g, ok := c.guest(id)
		if !ok {
			out = append(out, Outcome{Session: id, Reason: "guest " + id + " is not declared, so it was not reached"})
			continue
		}
		a := c.ask(ctx, g, "verify", "--wait", seconds(c.VerifyWait))
		out = append(out, judgeVerify(g, a))
	}
	return out
}

func judgeVerify(g Guest, a answer) Outcome {
	if a.Fault != nil || a.Code != 0 {
		return Outcome{Session: g.Name, Reason: a.why(g)}
	}
	var dead []string
	alive := 0
	for _, line := range strings.Split(a.Stdout, "\n") {
		words := strings.Fields(line)
		if len(words) < 2 {
			continue
		}
		switch words[0] {
		case "OK":
			alive++
		case "DEAD":
			dead = append(dead, words[1])
		}
	}
	if len(dead) > 0 {
		return Outcome{Session: g.Name, Reason: "guest " + g.Name + ": dead seats: " + strings.Join(dead, ", ")}
	}
	if alive == 0 {
		return Outcome{Session: g.Name, Reason: "guest " + g.Name + " named no seat, so nothing was verified"}
	}
	return Outcome{Session: g.Name, OK: true}
}
