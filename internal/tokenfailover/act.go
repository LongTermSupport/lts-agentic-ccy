package tokenfailover

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessprobe"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func unknown(why string) outcome { return outcome{state: stateUnknown, detail: why} }

func failure(format string, args ...any) outcome {
	return outcome{state: stateFailed, detail: fmt.Sprintf(format, args...), code: exitFailed}
}

// act is what a run does for one session, before its record is judged (E10 to E19, E22).
func (r *runner) act(v *view) outcome {
	switch {
	case isHostSeat(v.l.name):
		return unknown(hostSeatWhy)
	case !v.running:
		return r.notRunning(v)
	case v.unknown != "":
		return unknown(v.unknown)
	case !v.haveRec:
		return r.lostRecord(v)
	case !v.limited:
		if err := r.clearWait(v.l.name); err != nil {
			return failure("%v", err)
		}

		return r.compactEarly(v).said(r.forgetUncompacted(v.l.name))
	}

	return r.limitedSession(v)
}

// clearWait forgets a session's cooldown record and its wait for a reset, unless this is a dry
// run.
func (r *runner) clearWait(name string) error {
	if r.cfg.DryRun {
		return nil
	}

	if err := r.st.clearWaiting(name); err != nil {
		return err
	}

	return r.st.clearCooldown(name)
}

// forgetUncompacted clears the session's record of a missed compaction and says, as text for the
// session's line, when it could not: the record is bookkeeping, harmless to the report once the
// session is not on the token it names, so a fault in it must not hold a session on a limited
// token or fail the run's other sessions. A dry run clears nothing.
func (r *runner) forgetUncompacted(name string) string {
	if r.cfg.DryRun {
		return ""
	}

	if err := r.st.clearUncompacted(name); err != nil {
		return fmt.Sprintf("its record of a missed compaction could not be cleared (%v); it is harmless and the next run clears it", err)
	}

	return ""
}

// said is the outcome with a note added to its detail, when there is one.
func (o outcome) said(note string) outcome {
	if note != "" {
		o.detail += "; " + note
	}

	return o
}

// earliestReset is the soonest a listed token comes back, from the exhaustion times the run
// keeps (and the session's own reset, when its report names one), or 0 when no token is noted
// out of usage: then there is nothing to wait for and the session is simply out of room.
func (r *runner) earliestReset(l listed, ownReset int64) (int64, error) {
	at := r.epoch()

	var earliest int64

	if ownReset > at {
		earliest = ownReset
	}

	for _, token := range l.tokens {
		until, held, err := r.st.exhaustedUntil(token, at)
		if err != nil {
			return 0, err
		}

		if held && (earliest == 0 || until < earliest) {
			earliest = until
		}
	}

	return earliest, nil
}

// waitsForReset is the line of a session that is still waiting for a token to come back, or ""
// once the reset has passed (or none was recorded): it is looked at again, and moved if a token
// has come back.
func (r *runner) waitsForReset(name string) (string, error) {
	until, found, err := r.st.waiting(name)
	if err != nil || !found || until <= r.epoch() {
		return "", err
	}

	return "waiting for a token to come back, the earliest reset is " + time.Unix(until, 0).UTC().Format(time.RFC3339), nil
}

// notRunning is E18: a copy kept by a move means the move did not finish.
func (r *runner) notRunning(v *view) outcome {
	if err := r.clearWait(v.l.name); err != nil {
		return failure("%v", err)
	}

	note := r.forgetUncompacted(v.l.name)

	if !v.haveCopy {
		why := "no tmux session, so nothing to move"
		if r.born[v.l.name].Over {
			why = "its session is over and only its pane is held, so nothing to move"
		}

		return outcome{state: stateNotRun, detail: why}.said(note)
	}

	// A record marked restore off was written after the copy, by somebody stopping the session:
	// the copy would have a boot start it again, so the record stays and the copy goes.
	keep := v.haveRec && !v.rec.Restore

	if !r.cfg.DryRun {
		var err error
		if !keep {
			err = r.putBack(v.l.name, v.copyRaw)
		}

		if err == nil {
			err = r.st.dropMoved(v.l.name)
		}

		if err != nil {
			return failure("%v", err)
		}
	}

	if keep {
		return failure("a move began and the session is not running; its record, marked restore off since, is kept").said(note)
	}

	return failure("a move began and the session is not running; its record is put back").said(note)
}

// putBack writes a kept copy of a session's record back whole.
func (r *runner) putBack(name string, raw []byte) error {
	if err := r.store.PutRaw(name, raw); err != nil {
		return fmt.Errorf("put back the record of %s: %w", name, err)
	}

	return nil
}

// today is the date a token file must be after to be usable (E14).
func (r *runner) today() string { return r.now().Format("2006-01-02") }

// usable is a token with a file dated after today that is not noted out of usage.
func (r *runner) usable(token string) (bool, error) {
	earliest, found, err := earliestTokenFile(r.pool, token)
	if err != nil || !found || earliest <= r.today() {
		return false, err
	}

	held, err := r.st.isHeld(token, r.epoch())

	return !held, err
}

const (
	nextFound = iota
	nextLastResort
	nextNone
	nextNoOther
)

// resetsSooner is whether a weekly reset at 'at' is strictly sooner than one at 'than'; 0 is a reset
// the report did not give, which is later than any that it did.
func resetsSooner(at, than int64) bool {
	return at != 0 && (than == 0 || at < than)
}

// nextToken is E14: the token other than the current one that is usable, not busy under another
// judged session, and reads ok, from the earliest tier of the list that has one; within a tier the
// one whose weekly allowance resets soonest (the first listed on a tie). The order of the tiers is
// the priority between groups of tokens, which a reset time must never override. Failing that,
// when allowed, the first not over in the list's order.
func (r *runner) nextToken(l listed, current string, allowLast bool) (string, int, error) {
	if len(without(l.tokens, current)) == 0 {
		return "", nextNoOther, nil
	}

	if !r.report.Usable() {
		return "", nextNone, nil
	}

	last := ""

	for _, tier := range l.tiers {
		pick, err := r.pickInTier(l.name, without(tier, current))
		if err != nil {
			return "", nextNone, err
		}

		if pick.best != "" {
			return pick.best, nextFound, nil
		}

		if last == "" {
			last = pick.last
		}
	}

	if last != "" && allowLast {
		return last, nextLastResort, nil
	}

	return "", nextNone, nil
}

// pickInTier offers the tokens of one tier, in the list's order, to a choice.
func (r *runner) pickInTier(session string, tokens []string) (choice, error) {
	var pick choice

	for _, token := range tokens {
		usable, err := r.usable(token)
		if err != nil {
			return choice{}, err
		}

		if !usable {
			continue
		}

		verdict, known := r.report.Token(token)
		if known && verdict.Verdict == VerdictRejected {
			continue
		}

		pick.consider(token, verdict, known, !r.busyElsewhere(token, session))
	}

	return pick, nil
}

// choice is the token a move would go to: the best that reads ok and is free, and failing that the
// first not over.
type choice struct {
	best, last string
	bestReset  int64
}

// consider offers a usable token, not rejected, in the list's order.
func (c *choice) consider(token string, verdict TokenVerdict, known, free bool) {
	if known && verdict.Verdict == VerdictOK && free {
		// The allowance that resets soonest is spent first; the list order breaks a tie, and a
		// token that reports no reset is no sooner than one that does.
		if c.best == "" || resetsSooner(verdict.WeeklyReset, c.bestReset) {
			c.best, c.bestReset = token, verdict.WeeklyReset
		}

		return
	}

	if c.last == "" && (!known || verdict.Verdict != VerdictOver) {
		c.last = token
	}
}

// without is the tokens other than current, in order, leaving tokens as it was.
func without(tokens []string, current string) []string {
	return slices.DeleteFunc(slices.Clone(tokens), func(token string) bool { return token == current })
}

func (r *runner) busyElsewhere(token, session string) bool {
	for name := range r.busy[token] {
		if name != session {
			return true
		}
	}

	return false
}

// limitedSession is a running session at its limit: choose the next token, then refusals, the
// cooldown and the move (E14 to E17).
func (r *runner) limitedSession(v *view) outcome {
	line, err := r.waitsForReset(v.l.name)
	if err != nil {
		return failure("%v", err)
	}

	if line != "" {
		return outcome{state: stateWaiting, detail: line}
	}

	next, how, err := r.nextToken(v.l, v.token, true)

	switch {
	case err != nil:
		return failure("%v", err)
	case how == nextNoOther:
		return outcome{state: stateNoRoom, detail: fmt.Sprintf("limited on %s, and no other token is listed for it", v.token)}
	case how == nextNone:
		return r.noRoom(v)
	}

	if why := r.refusal(v); why != "" {
		return outcome{state: stateRefused, detail: why, code: exitRefused}
	}

	wait, line, err := r.cooldown(v)
	if err != nil {
		return failure("%v", err)
	}

	if wait {
		return outcome{state: stateCooldown, detail: line}
	}

	return r.move(v, next, how == nextLastResort)
}

// noRoom is a limited session with no listed token to move to. When a listed token is noted out
// of usage until a reset, the earliest reset is recorded and named on the line, so the next runs
// leave the session alone until then; the exit is the one it always was.
func (r *runner) noRoom(v *view) outcome {
	detail := fmt.Sprintf("limited on %s, and no listed token has headroom", v.token)

	earliest, err := r.earliestReset(v.l, v.reset)
	if err != nil {
		return failure("%v", err)
	}

	if earliest > 0 {
		detail += "; the earliest reset is " + time.Unix(earliest, 0).UTC().Format(time.RFC3339)

		if !r.cfg.DryRun {
			if err := r.tellCoordinator(v, earliest); err != nil {
				return failure("%v", err)
			}

			if err := r.st.setWaiting(v.l.name, earliest); err != nil {
				return failure("%v", err)
			}
		}
	}

	return outcome{state: stateNoRoom, detail: detail, code: exitNoHeadroom}
}

// tellCoordinator sends the team's coordinator one message for an episode of an empty range: the
// session, the tokens of its list by name and the earliest reset, never a value. The episode is
// marked only once the message went, so a failed send is tried again on the next run.
func (r *runner) tellCoordinator(v *view, earliest int64) error {
	sent, err := r.st.alerted(v.l.name)
	if err != nil {
		return err
	}

	if sent {
		return nil
	}

	text := fmt.Sprintf("WARN token range empty: session %s is limited on %s and no listed token has headroom\ntokens: %s\nearliest reset: %s\n",
		v.l.name, v.token, strings.Join(v.l.tokens, ", "), time.Unix(earliest, 0).UTC().Format(time.RFC3339))

	_, err = r.deps.Runner.Run(r.ctx, execx.Cmd{Name: "teamchat", Args: []string{"say", "--to-coordinator"}, Stdin: strings.NewReader(text)})
	if err != nil {
		var exit *execx.ExitError
		if errors.As(err, &exit) && execx.ExitedNonZero(err) {
			return fmt.Errorf("cannot tell the coordinator: %w: %s", err, strings.TrimSpace(exit.Stderr))
		}

		return fmt.Errorf("cannot tell the coordinator: %w", err)
	}

	return r.st.setAlerted(v.l.name)
}

// refusal is E15: why a limited session is not moved, or "".
func (r *runner) refusal(v *view) string {
	names, malformed := tokenArgs(v.rec.Args)

	switch {
	case !v.rec.Restore:
		return "its record says restore=no, so nothing would bring it back"
	case malformed || len(names) == 0:
		return "it was a Quick Launch (its record has no --token), so a restore cannot be told which token"
	}

	if starts := r.restoreWouldStart(v.l.name); len(starts) > 0 {
		return "the restore would also start " + strings.Join(starts, ", ")
	}

	pane, err := r.tmux.CapturePane(r.ctx, v.l.name, true)
	if err != nil {
		return fmt.Sprintf("its screen could not be read: %v", err)
	}

	state := screen.ClaudeState(pane)

	switch state {
	case screen.Ready:
		return ""
	case screen.Busy, screen.Typed, screen.NotDrawn:
		return fmt.Sprintf("its screen is %s, not ready", state)
	}

	return fmt.Sprintf("its screen is %s, which is not known", state)
}

// restoreWouldStart are the other recorded sessions the restore would start: restore=yes, not
// running, and StartPlan's answer (a record it cannot judge counts as one that would start).
func (r *runner) restoreWouldStart(name string) []string {
	var starts []string

	for _, rec := range r.records.Records {
		if b, listedNow := r.born[rec.Name]; (listedNow && !b.Over) || rec.Name == name || !rec.Restore {
			continue
		}

		plan, err := conversation.StartPlan(rec, r.where)

		switch {
		case err == nil && plan.Fresh:
			starts = append(starts, rec.Name+" (fresh)")
		case err == nil:
			starts = append(starts, rec.Name)
		case !conversation.Unresumable(err):
			starts = append(starts, rec.Name+" (its start cannot be judged)")
		}
	}

	for _, file := range r.records.UnreadableFiles {
		starts = append(starts, filepath.Base(file)+" (its record cannot be read)")
	}

	slices.Sort(starts)

	return starts
}

// cooldown is E16: whether the session still waits, and the line saying so.
func (r *runner) cooldown(v *view) (bool, string, error) {
	created := v.born.Created
	record, found, err := r.st.cooldown(v.l.name)
	note := ""

	switch {
	case err != nil:
		found, note = false, "; its wait record was unreadable, so the wait starts again"
	case found && record.created != created:
		found, note = false, "; another tmux session of the name, so the wait starts again"
	}

	if !found {
		jitter := int64(0)
		if limit := int64(r.cfg.Jitter / time.Second); limit > 0 {
			drawn, err := r.deps.Rand(limit + 1)
			if err != nil {
				return false, "", fmt.Errorf("drawing the wait's jitter: %w", err)
			}

			jitter = drawn
		}

		record = cooldown{created: created, first: r.epoch(), jitter: jitter}

		if !r.cfg.DryRun {
			if err := r.st.setCooldown(v.l.name, record); err != nil {
				return false, "", err
			}
		}
	}

	until := record.first + int64(r.cfg.Cooldown/time.Second) + record.jitter
	if left := until - r.epoch(); left > 0 {
		return true, fmt.Sprintf("%ds left: limited on %s (%s)%s", left, v.token, v.usage, note), nil
	}

	return false, "", nil
}

// interrupted is whether TERM or INT has arrived (E19).
func (r *runner) interrupted() bool {
	if r.signal != nil {
		return true
	}

	select {
	case sig := <-r.deps.Interrupts:
		r.signal = sig

		return true
	default:
		return false
	}
}

var errInterrupted = errors.New("interrupted")

// ending is the close's wait for a killed session's processes, over this run's clock.
func (r *runner) ending() sessclose.Ending {
	return sessclose.Ending{
		Now: r.now, Waits: sessclose.DefaultWaits, Alive: r.deps.Alive, Children: r.deps.Children,
		Sleep: func(d time.Duration) error { return r.deps.Sleep(r.ctx, d) },
	}
}

// waitFor polls until done, the limit passes or an interrupt arrives.
func (r *runner) waitFor(limit time.Duration, done func() (bool, error)) (bool, error) {
	deadline := r.now().Add(limit)

	for {
		ok, err := done()
		if err != nil || ok {
			return ok, err
		}

		if r.interrupted() {
			return false, errInterrupted
		}

		if !r.now().Before(deadline) {
			return false, nil
		}

		if err := r.deps.Sleep(r.ctx, pollEvery); err != nil {
			return false, fmt.Errorf("waiting: %w", err)
		}
	}
}

// labelsOf is the ccy-token of each running container carrying the filter label.
func (r *runner) labelsOf(filter string) ([]string, error) {
	return sessprobe.LabelValues(r.ctx, r.deps.Runner, filter, tokenLabel)
}

// move is E17 and E19.
func (r *runner) move(v *view, next string, lastResort bool) outcome {
	project := "ccy-project=" + registry.ProjectName(v.rec.Dir)

	have, err := r.labelsOf(project)
	if err != nil {
		return failure("%v", err)
	}

	if len(have) != 1 || have[0] != v.token {
		return outcome{state: stateRefused, detail: fmt.Sprintf("its project has containers on %v, not exactly one on %s", have, v.token), code: exitRefused}
	}

	suffix, code := "", exitOK
	if lastResort {
		suffix, code = " (LAST RESORT: no listed token reads ok)", exitUnreadable
	}

	detail := fmt.Sprintf("%s -> %s%s", v.token, next, suffix)

	if r.cfg.DryRun {
		return outcome{state: stateWouldMove, detail: detail + ", compacting it first", code: code}
	}

	m := &mover{r: r, v: v, next: next, project: project}

	if out, done := m.compactFirst(); done {
		return out
	}

	if out, done := m.prepare(); done {
		return out
	}

	if out, done := m.endSession(); done {
		return out
	}

	return m.restart(detail, code).said(m.note)
}

// mover is one move in progress.
type mover struct {
	r       *runner
	v       *view
	next    string
	project string
	phase   string
	copyRaw []byte
	ended   bool
	// note is what the session's line says besides the move: a fault that did not stop it.
	note string
}

// abort is an interrupt (E19): say the phase reached; once the session was ended put its record
// back and ask the restore to start without waiting; before that undo the rewrite.
func (m *mover) abort() outcome {
	m.r.stopped = true
	name := m.v.l.name

	if !m.ended {
		if err := errors.Join(m.r.writeKeepingOff(m.v.rec), m.r.st.dropMoved(name)); err != nil {
			return failure("interrupted while %s, and its record could not be restored: %v", m.phase, err)
		}

		return failure("interrupted while %s; nothing was ended and its record is as it was", m.phase)
	}

	if err := m.ensureRecord(); err != nil {
		return failure("interrupted while %s, and its record could not be put back: %v", m.phase, err)
	}

	if err := m.r.sd.StartUser(m.r.ctx, restoreUnit, false); err != nil {
		return failure("interrupted while %s; the restore could not be asked to start: %v", m.phase, err)
	}

	return failure("interrupted while %s; its record is put back and the restore is asked to start", m.phase)
}

// writeKeepingOff writes a record read earlier in the run, without turning restore back on when
// the record has been marked off since.
func (r *runner) writeKeepingOff(rec registry.Record) error {
	current, err := r.store.Get(rec.Name)

	switch {
	case errors.Is(err, registry.ErrNoRecord):
	case err != nil:
		return fmt.Errorf("read the record of %s again: %w", rec.Name, err)
	case !current.Restore:
		rec.Restore = false
	}

	if err := r.store.Write(rec); err != nil {
		return fmt.Errorf("write the record of %s: %w", rec.Name, err)
	}

	return nil
}

// ensureRecord puts the kept copy back when the trampoline deleted the record.
func (m *mover) ensureRecord() error {
	_, err := m.r.store.Get(m.v.l.name)

	switch {
	case err == nil:
		return nil
	case !errors.Is(err, registry.ErrNoRecord):
		return fmt.Errorf("check the record: %w", err)
	}

	return m.r.putBack(m.v.l.name, m.copyRaw)
}

// prepare rewrites the record, keeps a copy and notes a hard limit's token.
func (m *mover) prepare() (outcome, bool) {
	m.phase = "rewriting its record"
	rec := m.v.rec
	rec.Args = withToken(rec.Args, m.next)

	// A move ends the session and writes its record again, so one somebody has marked restore off
	// since the run read it is left alone.
	current, err := m.r.store.Get(m.v.l.name)
	if err != nil {
		return failure("%v", err), true
	}

	// refusal turned away a record that said off when the run read it, so off here is newer. rec is
	// no witness: compactFirst reads the record again after its wait, and may hold the change.
	if !current.Restore {
		return failure("its record was marked restore off since it was read; nothing is moved"), true
	}

	if err := m.r.store.Write(rec); err != nil {
		return failure("%v", err), true
	}

	raw, err := m.r.store.Raw(m.v.l.name)
	if err != nil {
		return failure("%v", err), true
	}

	m.copyRaw = raw

	if err := m.r.st.keepMoved(m.v.l.name, raw); err != nil {
		return failure("%v", err), true
	}

	if m.v.hard && !m.tokenRejected() {
		m.phase = "noting the token out of usage"

		if err := m.r.st.noteExhausted(m.v.token, m.v.reset, m.r.epoch()); err != nil {
			return failure("%v", err), true
		}
	}

	if m.r.interrupted() {
		return m.abort(), true
	}

	return outcome{}, false
}

// tokenRejected is whether the provider rejects the session's token. A used-up token is noted out
// of usage until its window resets; a rejected one has nothing to wait for, and a token replaced
// under the same name is usable at once.
func (m *mover) tokenRejected() bool {
	verdict, known := m.r.report.Token(m.v.token)

	return known && verdict.Verdict == VerdictRejected
}

// endSession kills the tmux session, waits out its panes' processes, puts back a record the
// trampoline deleted and waits for the old container to go.
func (m *mover) endSession() (outcome, bool) {
	m.phase = "ending its tmux session"
	ending := m.r.ending()

	pids, err := ending.Processes(m.r.ctx, m.r.tmux, m.v.l.name)
	if err != nil {
		return failure("%v", err), true
	}

	if err := m.r.tmux.KillSession(m.r.ctx, m.v.l.name); err != nil && !errors.Is(err, tmuxccy.ErrSessionGone) {
		return failure("%v", err), true
	}

	m.ended = true
	m.phase = "waiting for its processes to end"

	// An interrupt does not cut this wait: what it puts back first could still be removed.
	if err := ending.Wait(pids); err != nil {
		return failure("%v", err), true
	}

	if m.r.interrupted() {
		return m.abort(), true
	}

	m.phase = "putting its record back"

	if err := m.ensureRecord(); err != nil {
		return failure("%v", err), true
	}

	m.phase = "waiting for the old container to go"

	gone, err := m.r.waitFor(m.r.cfg.StopWait, func() (bool, error) {
		labels, labelErr := m.r.labelsOf("ccy-session=" + m.v.l.name)

		return len(labels) == 0, labelErr
	})

	switch {
	case errors.Is(err, errInterrupted):
		return m.abort(), true
	case err != nil:
		return failure("%v", err), true
	case !gone:
		return failure("its old container is still running after %s", m.r.cfg.StopWait), true
	}

	return outcome{}, false
}

// restart starts the restore and waits for the session and a container on the new token.
func (m *mover) restart(detail string, code int) outcome {
	m.phase = "starting the restore"

	if err := m.r.sd.StartUser(m.r.ctx, restoreUnit, true); err != nil {
		return failure("%v", err)
	}

	m.phase = "waiting for the session to start again"

	back, err := m.r.waitFor(m.r.cfg.StartWait, func() (bool, error) { return m.r.backOn(m.v.l.name, m.project, m.next) })

	switch {
	case errors.Is(err, errInterrupted):
		return m.abort()
	case err != nil:
		return failure("%v", err)
	case !back:
		return outcome{state: stateUnsure, detail: fmt.Sprintf("%s: the session was not back on %s after %s", detail, m.next, m.r.cfg.StartWait), code: exitUnconfirmed}
	}

	if err := errors.Join(m.r.st.dropMoved(m.v.l.name), m.r.st.clearCooldown(m.v.l.name), m.r.st.clearWaiting(m.v.l.name)); err != nil {
		return failure("%v", err)
	}

	return outcome{state: stateMoved, detail: detail, code: code, moved: true}
}

// backOn is whether the tmux session exists again and a project container runs on token.
func (r *runner) backOn(name, project, token string) (bool, error) {
	born, err := r.tmux.Born(r.ctx)
	if err != nil {
		return false, fmt.Errorf("looking for the session: %w", err)
	}

	if !slices.ContainsFunc(born, func(b tmuxccy.Born) bool { return b.Name == name && !b.Over }) {
		return false, nil
	}

	labels, err := r.labelsOf(project)

	return slices.Contains(labels, token), err
}

// retargetRecord is E20 and E21: the record's own token is judged on every run.
func (r *runner) retargetRecord(v *view, out outcome) outcome {
	if out.moved || !v.haveRec || !r.report.Usable() || !v.rec.Restore {
		return out
	}

	current, err := r.store.Get(v.l.name)
	if err != nil {
		return failure("the record of %s cannot be read again: %v", v.l.name, err)
	}

	names, malformed := tokenArgs(current.Args)
	if malformed || len(names) != 1 {
		return out
	}

	token := names[0]
	verdict, known := r.report.Token(token)

	held, err := r.st.isHeld(token, r.epoch())
	if err != nil {
		return failure("%v", err)
	}

	usedUp := (known && verdict.Stuck()) || held
	if !usedUp && (!known || verdict.Verdict != VerdictOver) {
		return out
	}

	next, how, err := r.nextToken(v.l, token, usedUp)
	if err != nil {
		return failure("%v", err)
	}

	if how == nextNone || how == nextNoOther {
		if usedUp {
			out.detail += fmt.Sprintf("; its record names %s, which is used up, and no token has headroom", token)
			out.code = max(out.code, exitNoHeadroom)
		}

		return out
	}

	return r.rewrite(current, out, token, next)
}

// rewrite points a record at another token, or says it would in a dry run.
func (r *runner) rewrite(rec registry.Record, out outcome, from, to string) outcome {
	rec.Args = withToken(rec.Args, to)
	note := fmt.Sprintf("its record was retargeted %s -> %s", from, to)

	if r.cfg.DryRun {
		note = fmt.Sprintf("its record would be retargeted %s -> %s", from, to)
	} else if err := r.store.Write(rec); err != nil {
		return failure("%v", err)
	}

	if out.state == stateOK || out.state == stateNotRun {
		state := stateRetarget
		if r.cfg.DryRun {
			state = stateWouldRet
		}

		return outcome{state: state, detail: fmt.Sprintf("%s -> %s (%s)", from, to, out.detail), code: out.code}
	}

	out.detail += "; " + note

	return out
}

// lostRecord is E22 and E23: a declared session whose record is gone and whose pane shows its
// launcher exited is declared again.
func (r *runner) lostRecord(v *view) outcome {
	name := v.l.name

	if v.haveCopy {
		return unknown("it has no record, and a copy is kept from a move that did not finish")
	}

	pane, err := r.tmux.CapturePane(r.ctx, name, false)
	if err != nil {
		return unknown(err.Error())
	}

	if !screen.LauncherExited(pane) {
		return unknown("it has no record, and its pane does not show a launcher that exited")
	}

	containers, err := r.labelsOf("ccy-session=" + name)
	if err != nil {
		return unknown(fmt.Sprintf("it has no record, and its containers cannot be listed: %v", err))
	}

	if len(containers) > 0 {
		return unknown("it has no record, and a container runs")
	}

	d, why := r.declaration(name)
	if why != "" {
		return unknown(why)
	}

	token, how, err := r.nextToken(v.l, "", false)

	switch {
	case err != nil:
		return failure("%v", err)
	case how != nextFound:
		return outcome{state: stateNoRoom, detail: "its record is lost and no listed token has headroom", code: exitNoHeadroom}
	}

	if r.cfg.DryRun {
		return outcome{state: stateWouldRec, detail: fmt.Sprintf("declared again on %s", token)}
	}

	return r.redeclare(name, d, token, pane)
}

// declaration is the session's declaration, or why it cannot be used (E23).
func (r *runner) declaration(name string) (declaration, string) {
	if !r.declRan {
		r.decl, r.declWhy = readDeclarations(filepath.Join(r.base, declarations))
		r.declRan = true
	}

	if r.declWhy != "" {
		return declaration{}, r.declWhy
	}

	d, ok := r.decl[name]

	switch {
	case !ok:
		return declaration{}, "the declarations do not declare it"
	case !d.running:
		return declaration{}, "its declaration says it does not run, while its pane is held"
	}

	record := registry.Record{Name: name, Dir: d.dir, Launcher: "claude-yolo", Prefix: "ccy", Restore: true, FreshIfNoConversation: d.fresh, Args: d.args}

	plan, err := conversation.StartPlan(record, r.where)
	if err != nil {
		return declaration{}, fmt.Sprintf("it has no conversation to resume and no fresh mark: %v", err)
	}

	d.fresh = plan.Fresh && d.fresh

	return d, ""
}

// redeclare ends the held pane, declares the session again, checks the record, keeps a copy and
// starts the restore.
func (r *runner) redeclare(name string, d declaration, token, held string) outcome {
	again, err := r.tmux.CapturePane(r.ctx, name, false)
	if err != nil || again != held {
		return unknown("its pane changed while it was judged")
	}

	if err := r.tmux.KillSession(r.ctx, name); err != nil && !errors.Is(err, tmuxccy.ErrSessionGone) {
		return failure("%v", err)
	}

	args := []string{"declare", "--name", name}
	if d.fresh {
		args = append(args, "--fresh-if-no-conversation")
	}

	args = append(args, d.dir, "--", "--token", token)
	args = append(args, d.args...)

	if _, err := r.deps.Runner.Run(r.ctx, execx.Cmd{Name: "ccy-sessions", Args: args}); err != nil {
		return failure("ccy-sessions declare: %v", err)
	}

	raw, err := r.store.Raw(name)
	if err != nil {
		return failure("declared again, but its record is not there: %v", err)
	}

	if err := r.st.keepMoved(name, raw); err != nil {
		return failure("%v", err)
	}

	if err := r.sd.StartUser(r.ctx, restoreUnit, true); err != nil {
		return failure("%v", err)
	}

	back, err := r.waitFor(r.cfg.StartWait, func() (bool, error) { return r.backOn(name, "ccy-project="+registry.ProjectName(d.dir), token) })
	if err != nil {
		return failure("%v", err)
	}

	if !back {
		return outcome{state: stateUnsure, detail: fmt.Sprintf("declared again on %s, but the session was not back after %s", token, r.cfg.StartWait), code: exitUnconfirmed}
	}

	if err := r.st.dropMoved(name); err != nil {
		return failure("%v", err)
	}

	return outcome{state: stateRecreated, detail: fmt.Sprintf("declared again on %s", token)}
}
