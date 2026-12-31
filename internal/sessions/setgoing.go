package sessions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/boottime"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

// setGoingContinue is what set-going types. A restored session is never compacted: its
// compaction belongs before the reboot (ccy-sessions wind-down, fedora-desktop#290), where it
// still has the work in hand, and after it the cache is cold either way.
const setGoingContinue = "continue"

// lookKind is what a restored session's pane shows.
type lookKind int

const (
	lookReady lookKind = iota
	lookUnreadable
	lookDead
	lookWaiting
	lookAttached
	lookNotDrawn
	lookBusy
	lookTyped
	lookBuilding
)

// buildWaitFactor bounds the wait on an image build: a build restarts the wait while it runs, up
// to this many times the wait, so a build that never ends is still a fault (lts-agentic-ccy#224).
const buildWaitFactor = 6

// look is one look at a session's pane: what it shows, and for a dead or waiting pane which.
type look struct {
	kind   lookKind
	detail string
}

// Why a session left alone is an expected outcome rather than a fault.
const (
	whyWaitingAtPrompt = "it waits at a launch prompt only a person can answer (an SSH key or passphrase, a token); answer it in the session"
	whyAttached        = "a person is attached to it, so nothing is typed over them"
	whyTyped           = "its input box holds text a person typed, so nothing is typed over it"
	whyBusy            = "it has taken input since this boot began and is working on it, so there is nothing to set going"
)

// atCodeModeConfirmation is a look at Claude Code's Code Mode confirmation, which ccy answers
// before claude starts and nobody else will.
func (l look) atCodeModeConfirmation() bool {
	return l.kind == lookWaiting && strings.HasPrefix(l.detail, screen.CodeModeConfirmation)
}

// expectedWhy is why leaving a session that looks like this alone is expected: it is a person's
// (at a prompt, attached, text typed). Empty for every other look, which is a fault when the
// session is left alone. Busy is not here: a spinner is no evidence of work (a launch still
// loading, or a hung turn), so setOne asks the transcript instead.
func (l look) expectedWhy() string {
	switch l.kind {
	case lookWaiting:
		if l.atCodeModeConfirmation() {
			return "" // ccy answers it itself: a session still at it is a fault
		}
		return whyWaitingAtPrompt
	case lookAttached:
		return whyAttached
	case lookTyped:
		return whyTyped + "; its box line reads " + l.detail
	case lookReady, lookUnreadable, lookDead, lookNotDrawn, lookBusy, lookBuilding:
	}
	return ""
}

// waitedOn is what a session not yet ready was last waited on: the reason, and why leaving it
// alone at the deadline is expected (empty when that would be a fault).
type waitedOn struct {
	reason string
	why    string
}

// goingRun is one set-going: the manifest as it now is, what each session not yet ready was
// waited on, how many were left alone as expected, and each fault ("name (reason)").
type goingRun struct {
	app      *App
	store    *restore.Store
	boot     string
	manifest restore.Manifest
	waited   map[string]waitedOn
	expected int
	faults   []string
	// only is the names a run was given; nil means every session still pending.
	only []string
	// building is the sessions the last pass saw at an image build: each one's wait starts again.
	building map[string]bool
	// live is the sessions the last pass saw on the server.
	live map[string]bool
	// over is those of them whose launcher has returned, the window held.
	over map[string]bool
}

// setGoing types each restored session's first input, continue, once its prompt has drawn. It
// waits (SetGoingWait at most) for the
// prompts to draw. One set-going runs at a time: a second restore in the same boot starts
// another, which waits here and then finds whatever that restore added still pending. With
// names it sets only those going (lts-agentic-ccy#223), so one team restored late is set going
// and another left as it is.
func (a *App) setGoing(ctx context.Context, args []string) term.ExitCode {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return a.usageError("'set-going' takes session names, not '" + arg + "'.")
		}
	}
	regdir, err := registry.Dir(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	store := restore.NewStore(regdir, a.cfg.BootIDFile)
	release, err := store.LockSetGoing(a.cfg.SetGoingWait)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			a.failErr(releaseErr)
		}
	}()
	g := &goingRun{app: a, store: store, waited: map[string]waitedOn{}}
	if err = g.begin(); err != nil {
		return term.ExitFailure
	}
	work := g.workLeft()
	if len(args) > 0 {
		if work, err = g.named(args); err != nil {
			return term.ExitFailure
		}
		g.only = work
	}
	if len(work) == 0 {
		none := "No session this boot's restore started"
		if len(args) > 0 {
			none = "None of the named sessions"
		}
		a.sayf("%s is waiting to be set going.\n", none)
		return g.verdict()
	}
	if err = g.loop(ctx, work); err != nil {
		return a.failed(err)
	}
	return g.verdict()
}

// verdict is the run's exit: a session left alone as expected is reported and is not a
// failure; every fault is named and fails the unit.
func (g *goingRun) verdict() term.ExitCode {
	if g.expected > 0 {
		g.app.sayf("%d restored session(s) were left alone as expected, each named above; that is not a fault.\n", g.expected)
	}
	if len(g.faults) > 0 {
		g.app.fail(fmt.Sprintf("%d restored session(s) could not be set going: %s. verify-restore reports them.", len(g.faults), strings.Join(g.faults, ", ")))
		return term.ExitFailure
	}
	return term.ExitOK
}

// begin reads this boot's manifest. A manifest from an earlier boot says nothing about this one.
func (g *goingRun) begin() error {
	a := g.app
	m, err := g.store.Read()
	if err != nil {
		a.failErr(err)
		a.fail("this boot's restore recorded no sessions, so nothing can be set going; journalctl --user -u ccy-sessions-restore -b --no-pager | cat says why.")
		return errReported
	}
	g.manifest = m
	if g.boot, err = g.store.BootID(); err != nil {
		a.failErr(err)
		return errReported
	}
	if m.Boot != g.boot {
		a.fail("the restore manifest is from an earlier boot: this boot's restore failed before writing one (journalctl --user -u ccy-sessions-restore -b --no-pager | cat), so nothing is set going.")
		return errReported
	}
	return nil
}

// workLeft is the names of the manifest's sessions still pending. A compacting entry is an
// older set-going's, which typed /compact; it is verify-restore's to judge, not this run's.
func (g *goingRun) workLeft() []string {
	var names []string
	for _, e := range g.manifest.Entries {
		if e.Going == restore.GoingPending && (g.only == nil || slices.Contains(g.only, e.Name)) {
			names = append(names, e.Name)
		}
	}
	return names
}

// named is the sessions of names that are waiting to be set going. A name the manifest does not
// hold fails the run before anything is typed or said of the others, so a mistyped name never
// reads as a session that was set going; a name that holds no pending entry is said not to be
// waiting. That is a fault only where the session was never set going.
func (g *goingRun) named(names []string) ([]string, error) {
	var unknown, work, notWaiting []string

	for _, name := range names {
		i := g.manifest.Index(name)

		switch {
		case i < 0:
			unknown = append(unknown, name)
		case g.manifest.Entries[i].Going != restore.GoingPending:
			going := g.manifest.Entries[i].Going
			notWaiting = append(notWaiting, fmt.Sprintf("%s: not waiting to be set going (%s)\n", name, going))
			if (going == restore.GoingNotStarted || going == restore.GoingUntouched) && !slices.Contains(g.faults, name) {
				g.faults = append(g.faults, name)
			}
		case !slices.Contains(work, name):
			work = append(work, name)
		}
	}

	if len(unknown) > 0 {
		g.app.fail("not in this boot's restore manifest: " + strings.Join(unknown, ", ") +
			"; verify-restore lists the sessions this boot's restore started.")

		return nil, errReported
	}

	for _, line := range notWaiting {
		g.app.sayf("%s", line)
	}

	return work, nil
}

// leaveAll leaves every named session alone for the same reason, as the entry now stands.
func (g *goingRun) leaveAll(names []string, reason string) error {
	for _, name := range names {
		i := g.manifest.Index(name)
		if i < 0 {
			continue
		}
		if err := g.leaveAlone(name, g.manifest.Entries[i].Going, reason); err != nil {
			return err
		}
	}
	return nil
}

// loop looks at the sessions again and again until each is set going or left alone, at the
// latest when its own deadline passes.
func (g *goingRun) loop(ctx context.Context, work []string) error {
	a := g.app
	start := a.Now()
	deadlines := map[string]time.Time{}
	for {
		g.building = map[string]bool{}
		live, attached, err := g.liveSessions(ctx)
		if err != nil {
			a.failErr(err)
			a.fail("the live session list could not be read, so no further session can be set going.")
			if leaveErr := g.leaveAll(work, "session-list-unreadable"); leaveErr != nil {
				return leaveErr
			}
			return errReported
		}
		if err = g.pass(ctx, work, live, attached); err != nil {
			return err
		}
		if g.manifest, err = g.store.Read(); err != nil {
			a.failErr(err)
			return errReported
		}
		if work = g.workLeft(); len(work) == 0 {
			return nil
		}
		if err = g.giveUpOverdue(work, start, deadlines); err != nil {
			return err
		}
		if work = g.workLeft(); len(work) == 0 {
			return nil
		}
		a.Pause(a.cfg.Poll, nil)
	}
}

// giveUpOverdue moves the deadline of each session at a build, then gives up each session whose
// own deadline has passed.
func (g *goingRun) giveUpOverdue(work []string, start time.Time, deadlines map[string]time.Time) error {
	for _, name := range work {
		deadline, seen := deadlines[name]
		if !seen {
			deadline = start.Add(g.app.cfg.SetGoingWait)
		}
		if g.building[name] {
			deadline = g.extended(deadline, start.Add(buildWaitFactor*g.app.cfg.SetGoingWait))
		}
		deadlines[name] = deadline
		if g.app.Now().Before(deadline) {
			continue
		}
		if err := g.giveUp([]string{name}, deadline.Sub(start)); err != nil {
			return err
		}
	}
	return nil
}

// extended is a building session's deadline once a pass has seen its build. A build in progress
// is not a prompt that failed to draw: the wait starts again from this look, up to limit.
func (g *goingRun) extended(deadline, limit time.Time) time.Time {
	if again := g.app.Now().Add(g.app.cfg.SetGoingWait); again.After(deadline) {
		deadline = again
	}

	if deadline.After(limit) {
		return limit
	}

	return deadline
}

// giveUp leaves each of these sessions alone, naming what it waited on. One still at a
// launch prompt is a person's to answer, as expected; any other wait that never ended is a fault.
func (g *goingRun) giveUp(work []string, waited time.Duration) error {
	waitedFor := strconv.FormatFloat(waited.Seconds(), 'f', -1, 64)
	for _, name := range work {
		i := g.manifest.Index(name)
		if i < 0 {
			continue
		}
		going := g.manifest.Entries[i].Going
		w := waitedOn{reason: "prompt-not-drawn"}
		if g.waited[name].reason != "" {
			w = g.waited[name]
		}
		if err := g.leave(name, going, w.reason+"-after-"+waitedFor+"s", w.why); err != nil {
			return err
		}
	}
	return nil
}

// liveSessions is which sessions are live and how many terminals are on each.
func (g *goingRun) liveSessions(ctx context.Context) (map[string]bool, map[string]int, error) {
	// Every session, not only the running ones: a held one is judged by its pane, which gives the
	// reason it stopped, rather than reported as not there.
	sessions, err := g.app.Tmux.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	live, attached := map[string]bool{}, map[string]int{}
	g.over = map[string]bool{}
	for _, s := range sessions {
		live[s.Name], attached[s.Name], g.over[s.Name] = true, s.Attached, s.Over
	}
	return live, attached, nil
}

// pass acts once on each session still to go.
func (g *goingRun) pass(ctx context.Context, work []string, live map[string]bool, attached map[string]int) error {
	g.live = live
	for _, name := range work {
		i := g.manifest.Index(name)
		if i < 0 {
			continue
		}
		if g.manifest.Entries[i].Going != restore.GoingPending {
			continue
		}
		if err := g.setOne(ctx, name, live[name], attached[name]); err != nil {
			return err
		}
	}
	return nil
}

// goingSet records what was done with one session, under the manifest's lock, only while its
// entry still says expect. Afterwards the manifest is read again as it now is.
func (g *goingRun) goingSet(name string, expect, going restore.Going, at time.Time, detail, transcriptPath string) error {
	a := g.app
	err := g.store.Update(g.boot, name, expect, restore.Change{Going: going, At: at, Detail: detail, Transcript: transcriptPath})
	switch {
	case err == nil:
	case errors.Is(err, restore.ErrNoLongerApplies):
		a.sayf("%s: its entry in the restore manifest changed while it was being set going (a second restore this boot); that entry stands.\n", name)
	default:
		a.failErr(err)
		a.fail("the restore manifest could not be updated for " + name + ".")
		return errReported
	}
	m, readErr := g.store.Read()
	if readErr != nil {
		a.failErr(readErr)
		return errReported
	}
	g.manifest = m
	return nil
}

// leaveAlone is set-going not touching the session because something went wrong: a fault,
// recorded as untouched with the reason, named on stderr and in the run's failure.
func (g *goingRun) leaveAlone(name string, expect restore.Going, reason string) error {
	g.faults = append(g.faults, name+" ("+reason+")")
	g.app.sayf("left %s untouched: %s\n", name, reason)
	return g.goingSet(name, expect, restore.GoingUntouched, time.Time{}, reason, "")
}

// leaveAsExpected is set-going not touching the session because that is right (a person has it,
// or must answer it, or it needs nothing): recorded as untouched with the reason, and named on
// stderr with why. It does not fail the run.
func (g *goingRun) leaveAsExpected(name string, expect restore.Going, reason, why string) error {
	g.expected++
	g.app.sayf("left %s alone, as expected: %s; %s\n", name, reason, why)
	return g.goingSet(name, expect, restore.GoingUntouched, time.Time{}, reason, "")
}

// leave leaves the session alone as expected when there is a why, else as a fault.
func (g *goingRun) leave(name string, expect restore.Going, reason, why string) error {
	if why != "" {
		return g.leaveAsExpected(name, expect, reason, why)
	}
	return g.leaveAlone(name, expect, reason)
}

// typeInto submits the text into the session's input box, each Enter on its own after the
// submit delay (an Enter arriving with the text is read as part of it), and checks that the box
// took it (tmuxccy.Submit).
func (a *App) typeInto(ctx context.Context, name, text string) error {
	return a.Tmux.Submit(ctx, name, text, tmuxccy.SubmitPace{Pause: a.cfg.SubmitDelay, Sleep: func(d time.Duration) { a.Pause(d, nil) }})
}

// sendFailure is the reason a session is left untouched when typing into it failed: its text
// never left the box, or a key or read failed.
func sendFailure(err error, reason string) string {
	if errors.Is(err, tmuxccy.ErrNotSubmitted) {
		return strings.Replace(reason, "send-failed", "not-submitted", 1)
	}
	return reason
}

// lookAt is what the session's pane shows.
func (g *goingRun) lookAt(ctx context.Context, name, prefix string, attached int) look {
	a := g.app
	pane, err := a.Tmux.CapturePane(ctx, name, true)
	if err != nil {
		a.failErr(err)
		return look{kind: lookUnreadable}
	}
	verdict := restore.Judge(prefix, true, screen.Plain(pane), restore.ContainerUp, restore.GoingOutcome{})
	switch verdict.State {
	case restore.StateDead, restore.StateNotStarted:
		// NOT-STARTED here is a pane held after an unattended stop: nothing runs, and the stop
		// file names why.
		if verdict, err = a.stopped(name, verdict); err != nil {
			return look{kind: lookUnreadable}
		}
		return look{kind: lookDead, detail: verdict.Detail}
	case restore.StateWaitingAtPrompt:
		return look{kind: lookWaiting, detail: verdict.Detail}
	case restore.StateOK, restore.StateStarting, restore.StateSettingGoing, restore.StateNotSetGoing:
		// The pane is neither dead nor at a prompt; what it is doing is read below.
	}
	// A person attached is at the keyboard: whatever they are doing, nothing is typed over it.
	if attached > 0 {
		return look{kind: lookAttached}
	}
	switch screen.ClaudeState(pane) {
	case screen.Ready:
		return look{kind: lookReady}
	case screen.Busy:
		return look{kind: lookBusy}
	case screen.Typed:
		// The box line as the pane holds it, escapes made visible: the evidence for the verdict.
		return look{kind: lookTyped, detail: strconv.Quote(screen.InputLine(pane))}
	case screen.NotDrawn:
	}
	if screen.AtImageBuild(pane) {
		return look{kind: lookBuilding}
	}
	return look{kind: lookNotDrawn}
}

// conversationOwner is the other running session already set going on this conversation. Two
// sessions that resume the same conversation: only one may drive it.
func (g *goingRun) conversationOwner(file, name string) string {
	for _, e := range g.manifest.Entries {
		if e.Name == name || e.Transcript != file || !g.live[e.Name] || g.over[e.Name] {
			continue
		}
		switch e.Going {
		case restore.GoingCompacting, restore.GoingCompact, restore.GoingContinue:
			return e.Name
		case restore.GoingNone, restore.GoingPending, restore.GoingUntouched, restore.GoingNotStarted, restore.GoingKeep:
		}
	}
	return ""
}

// claudeHome is where cc keeps its transcripts.
func (a *App) claudeHome() string { return conversation.ClaudeHome(a.Getenv) }

// setOne sets one pending session going once its prompt has drawn: it types continue. It is
// left pending while there is something to wait for; anything that cannot be
// read or sent leaves it untouched, with the reason.
func (g *goingRun) setOne(ctx context.Context, name string, live bool, attached int) error {
	i := g.manifest.Index(name)
	if i < 0 {
		return nil
	}
	e := g.manifest.Entries[i]
	if !live {
		return g.leaveAlone(name, restore.GoingPending, "session-not-running")
	}
	l := g.lookAt(ctx, name, e.Prefix, attached)
	if reason, wait, ready := g.notReady(l); !ready && l.kind != lookBusy {
		if wait {
			if l.kind == lookBuilding {
				g.building[name] = true
			}
			g.waited[name] = waitedOn{reason: reason, why: l.expectedWhy()}
			return nil
		}
		return g.leave(name, restore.GoingPending, reason, l.expectedWhy())
	}
	file, err := g.transcriptOf(e)
	if err != nil {
		g.app.failErr(err)
		return g.leaveAlone(name, restore.GoingPending, "no-transcript")
	}
	if l.kind == lookBusy {
		return g.judgeBusy(name, file)
	}
	if owner := g.conversationOwner(file, name); owner != "" {
		return g.leaveAsExpected(name, restore.GoingPending, "shares-conversation-with-"+owner,
			"only one session may drive a conversation, and "+owner+" is set going on it")
	}
	// Taken before typing, so whatever the input writes to the transcript is at or after it.
	at := g.app.Now()
	if err = g.app.typeInto(ctx, name, setGoingContinue); err != nil {
		g.app.failErr(err)
		return g.leaveAlone(name, restore.GoingPending, sendFailure(err, "send-failed"))
	}
	g.app.sayf("set %s going: %s.\n", name, restore.GoingContinue)
	return g.goingSet(name, restore.GoingPending, restore.GoingContinue, at, "", file)
}

// judgeBusy decides a pending session showing a spinner by what its transcript shows. Input
// taken since this boot began means it is working: left alone, as expected. None means the
// spinner is a launch still loading or a hung turn: waited on, so an idle prompt is set going
// on a later pass and one still busy at the deadline is a fault.
func (g *goingRun) judgeBusy(name, file string) error {
	since, err := g.bootStart()
	if err != nil {
		g.app.failErr(err)
		return g.leaveAlone(name, restore.GoingPending, "boot-time-unreadable")
	}
	took, err := g.app.Transcripts.TookInputSince(file, since)
	if err != nil {
		g.app.failErr(err)
		return g.leaveAlone(name, restore.GoingPending, "transcript-unreadable")
	}
	if took {
		return g.leaveAsExpected(name, restore.GoingPending, "busy-before-set-going", whyBusy)
	}
	g.waited[name] = waitedOn{reason: "busy-without-input"}
	return nil
}

// bootStart is when this boot began (Unix seconds, btime in /proc/stat): the earliest moment a
// restored session can have taken input, so input at or after it is work since the restore and
// input before it is the conversation's past.
func (g *goingRun) bootStart() (int64, error) {
	path := g.app.cfg.ProcStatFile
	if path == "" {
		path = boottime.Kernel
	}
	start, err := boottime.Read(path)
	if err != nil {
		return 0, fmt.Errorf("this boot's start time could not be read from %s: %w", path, err)
	}
	return start, nil
}

// notReady says why a pending session cannot be typed into yet: reason, and whether it is only
// worth waiting for (wait), or done when it is ready.
func (g *goingRun) notReady(l look) (string, bool, bool) {
	switch l.kind {
	case lookReady:
		return "", false, true
	case lookUnreadable:
		return "screen-unreadable", false, false
	case lookDead:
		return l.detail, false, false
	case lookWaiting:
		// Nobody answers the Code Mode confirmation, so it is not worth waiting for.
		return "waiting-at-prompt-" + l.detail, !l.atCodeModeConfirmation(), false
	case lookNotDrawn:
		return "prompt-not-drawn", true, false
	case lookBuilding:
		return "image-build-running", true, false
	case lookAttached:
		return "attached", false, false
	case lookBusy:
		return "busy-before-set-going", false, false
	case lookTyped:
		return "input-box-not-empty", false, false
	}
	return "", false, true
}

// transcriptOf is the conversation file the session resumes: the --resume'd one, else the
// newest.
func (g *goingRun) transcriptOf(e restore.Entry) (string, error) {
	dir, err := transcript.Dir(e.Prefix, e.Dir, g.app.claudeHome())
	if err != nil {
		return "", fmt.Errorf("transcript directory: %w", err)
	}
	file, err := transcript.For(dir, e.Resume)
	if err != nil {
		return "", fmt.Errorf("transcript: %w", err)
	}
	return file, nil
}
