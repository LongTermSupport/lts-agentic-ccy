package tokenfailover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessprobe"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/systemd"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/unitnames"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

const (
	restoreUnit    = unitnames.RestoreService
	usageTimeout   = 60 * time.Second
	pollEvery      = 2 * time.Second
	evidenceHold   = 5 * 3600
	listsFile      = "session-token-lists"
	declarations   = "session-declarations.json"
	tokenLabel     = "ccy-token"
	stateOK        = "OK"
	stateUnknown   = "UNKNOWN"
	stateNotRun    = "NOT-RUNNING"
	stateNoRoom    = "NO-HEADROOM"
	stateRefused   = "REFUSED"
	stateCooldown  = "COOLDOWN"
	stateWaiting   = "WAITING"
	stateMoved     = "MOVED"
	stateWouldMove = "WOULD-MOVE"
	stateFailed    = "FAILED"
	stateUnsure    = "UNCONFIRMED"
	// stateNotCompacted is a move that did not start because the session could not be compacted.
	stateNotCompacted = "NOT-COMPACTED"
	stateRetarget     = "RETARGETED"
	stateWouldRet     = "WOULD-RETARGET"
	stateRecreated    = "RECREATED"
	stateWouldRec     = "WOULD-RECREATE"
)

// outcome is one session's line.
type outcome struct {
	state, detail string
	code          int
	moved         bool
}

// view is what a run saw of one declared session before it acted on any.
type view struct {
	l        listed
	rec      registry.Record
	haveRec  bool
	copyRaw  []byte
	haveCopy bool
	born     tmuxccy.Born
	running  bool
	created  int64
	unknown  string
	token    string
	ev       Evidence
	limited  bool
	hard     bool
	reset    int64
	usage    string
}

// runner is one run of the command.
type runner struct {
	deps    Deps
	cfg     Config
	ctx     context.Context
	base    string
	st      state
	pool    string
	store   *registry.Store
	tmux    *tmuxccy.Tmux
	sd      *systemd.Systemd
	where   conversation.Where
	report  Report
	lists   []listed
	records registry.Listing
	born    map[string]tmuxccy.Born
	busy    map[string]map[string]bool
	decl    map[string]declaration
	declWhy string
	declRan bool
	signal  os.Signal
	stopped bool
	codes   map[int]bool
	out     []string
	outw    *sink
	errs    *sink
}

func (r *runner) now() time.Time { return r.deps.Now() }

func (r *runner) epoch() int64 { return r.now().Unix() }

func (r *runner) getenv(key string) string {
	value, set := r.deps.Lookup(key)
	if !set {
		return ""
	}

	return value
}

// fail says why a run cannot go on; its status is the environment's (exit 5).
func (r *runner) fail(format string, args ...any) int {
	r.errs.printf("_ccy-session-token-failover: "+format+"\n", args...)

	return exitEnvironment
}

// runSessions is the command's run: lock, read, judge, act, print.
func runSessions(ctx context.Context, deps Deps, cfg Config, out, errs *sink) int {
	r := &runner{deps: deps, cfg: cfg, ctx: ctx, outw: out, errs: errs, born: map[string]tmuxccy.Born{}, codes: map[int]bool{}, busy: map[string]map[string]bool{}}
	r.tmux = &tmuxccy.Tmux{Runner: deps.Runner}
	r.sd = &systemd.Systemd{Runner: deps.Runner}

	if code := r.open(); code != exitOK {
		return code
	}

	lock, err := r.st.lock()
	if err != nil {
		return r.fail("%v", err)
	}

	code := r.work()

	if err := lock.release(); err != nil {
		return r.fail("releasing the lock: %v", err)
	}

	return code
}

// open finds the directories and reads the lists (E6).
func (r *runner) open() int {
	sessions, err := registry.Dir(r.getenv)
	if err != nil {
		return r.fail("%v", err)
	}

	r.base = filepath.Dir(sessions)
	r.store = registry.New(sessions)
	r.st = state{dir: filepath.Join(r.base, "token-failover")}
	r.pool = filepath.Join(r.getenv("HOME"), ".claude-tokens", "ccy", "tokens")
	r.where = conversation.Here(r.getenv)

	data, err := mustRead(ListsPath(sessions))
	if err != nil {
		return r.fail("token lists: %v", err)
	}

	if r.lists, err = parseLists(data); err != nil {
		return r.fail("%v", err)
	}

	if err := r.st.ensure(); err != nil {
		return r.fail("%v", err)
	}

	return exitOK
}

func mustRead(path string) ([]byte, error) {
	data, found, err := readOptional(path)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, fmt.Errorf("%s is missing: the sessions play writes it", path)
	}

	return data, nil
}

// work judges every declared session, then acts on each in the lists' order.
func (r *runner) work() int {
	born, err := r.tmux.Born(r.ctx)
	if err != nil {
		return r.fail("%v", err)
	}

	for _, b := range born {
		r.born[b.Name] = b
	}

	if r.records, err = r.store.List(); err != nil {
		return r.fail("reading the session records: %v", err)
	}

	if len(r.lists) > 0 {
		r.readUsage()
	}

	views := make([]*view, 0, len(r.lists))

	for _, l := range r.lists {
		views = append(views, r.look(l))
	}

	for _, v := range views {
		if v.running && v.unknown == "" && v.token != "" && v.ev.Busy {
			if r.busy[v.token] == nil {
				r.busy[v.token] = map[string]bool{}
			}

			r.busy[v.token][v.l.name] = true
		}
	}

	for _, v := range views {
		if r.stopped {
			break
		}

		r.finish(v, r.act(v))
	}

	if len(r.out) > 0 {
		r.outw.printf("%s\n", strings.Join(r.out, "\n"))
	}

	return r.exitCode()
}

func (r *runner) exitCode() int {
	for _, code := range []int{exitFailed, exitUnconfirmed, exitRefused, exitNoHeadroom, exitUnreadable} {
		if r.codes[code] {
			return code
		}
	}

	return exitOK
}

func (r *runner) emit(text string) { r.out = append(r.out, text) }

// finish applies the record judgement (E20, E21), then prints the session's line.
func (r *runner) finish(v *view, out outcome) {
	if !isHostSeat(v.l.name) {
		out = r.retargetRecord(v, out)
	}

	r.codes[out.code] = true
	r.emit(fmt.Sprintf("%s %s %s", v.l.name, out.state, out.detail))
}

// readUsage runs `ccy --token-usage --json` once, from /, bounded (E7).
func (r *runner) readUsage() {
	r.report = r.usageReport()

	if r.report.Usable() {
		r.emit("token-usage " + r.report.Table())

		return
	}

	r.codes[exitUnreadable] = true
	r.emit("token-usage UNREADABLE " + r.report.Why())
}

// usageReport asks the installed launcher, by its path: ccy is a shell alias, which the timer
// does not have.
func (r *runner) usageReport() Report {
	launcher, err := registry.LauncherOf(r.getenv, "ccy")
	if err != nil {
		return unusable(err.Error())
	}

	ctx, cancel := context.WithTimeout(r.ctx, usageTimeout)
	defer cancel()

	res, err := r.deps.Runner.Run(ctx, execx.Cmd{Name: launcher, Args: []string{"--token-usage", "--json"}, Dir: "/", Stdin: strings.NewReader("")})

	switch {
	case err == nil:
		return ParseReport(res.Stdout, r.cfg.MaxUsage, r.epoch())
	case execx.IsNotInstalled(err):
		return unusable("no executable " + launcher + " was found to run --token-usage")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return unusable("ccy --token-usage did not finish in " + usageTimeout.String())
	default:
		return unusable(fmt.Sprintf("ccy --token-usage failed: %v", err))
	}
}

// look is what is known of one session: its record, its copy, its tmux session and, when it runs,
// the token it runs on and its project's evidence (E10 to E13).
func (r *runner) look(l listed) *view {
	v := &view{l: l}

	rec, err := r.store.Get(l.name)

	switch {
	case err == nil:
		v.rec, v.haveRec = rec, true
	case errors.Is(err, registry.ErrNoRecord):
	default:
		v.unknown = fmt.Sprintf("its record cannot be read: %v", err)
	}

	raw, found, copyErr := r.st.moved(l.name)
	if copyErr != nil && v.unknown == "" {
		v.unknown = copyErr.Error()
	}

	v.copyRaw, v.haveCopy = raw, found

	// A held pane with a record is not running; without one it is what the record is declared
	// again from.
	var listedNow bool

	v.born, listedNow = r.born[l.name]
	v.running = listedNow && (!v.born.Over || !v.haveRec)

	if !v.running || !v.haveRec || v.unknown != "" {
		return v
	}

	v.unknown = r.judgeRunning(v)

	return v
}

// daemonDir is the hooks daemon's runtime directory of a project: the daemon's own checkout keeps
// it in <dir>/untracked, any other project in <dir>/.claude/hooks-daemon/untracked.
func daemonDir(dir string) (string, bool, error) {
	for _, candidate := range []string{filepath.Join(dir, ".claude", "hooks-daemon", "untracked"), filepath.Join(dir, "untracked")} {
		info, err := os.Stat(candidate)
		if fsx.Absent(err) {
			continue
		}

		if err != nil {
			return "", false, fmt.Errorf("cannot look at %s: %w", candidate, err)
		}

		if info.IsDir() {
			return candidate, true, nil
		}
	}

	return "", false, nil
}

// usedByOthers names the other sessions, running or recorded, that use dir.
func (r *runner) usedByOthers(name, dir string) []string {
	var others []string

	for _, rec := range r.records.Records {
		if rec.Name != name && filepath.Clean(rec.Dir) == dir {
			others = append(others, rec.Name)
		}
	}

	for other, b := range r.born {
		if other != name && !b.Over && filepath.Clean(b.Path) == dir {
			others = append(others, other)
		}
	}

	slices.Sort(others)

	return others
}

// judgeRunning fills a running session's token, evidence and limits; it returns why the session
// is UNKNOWN, or "" (E10 to E13).
func (r *runner) judgeRunning(v *view) string {
	names, malformed := tokenArgs(v.rec.Args)

	switch {
	case malformed:
		return "its record has a --token with no name"
	case len(names) > 1:
		return "its record has two --token arguments"
	case !filepath.IsAbs(v.rec.Dir):
		return "its record has no absolute dir"
	}

	created, err := strconv.ParseInt(v.born.Created, 10, 64)
	if err != nil || created <= 0 {
		return fmt.Sprintf("its tmux session has no creation time (%q)", v.born.Created)
	}

	v.created = created

	dir := filepath.Clean(v.rec.Dir)

	daemon, ok, dirErr := daemonDir(dir)
	if dirErr != nil {
		return fmt.Sprintf("its project's hooks daemon runtime directory cannot be looked at: %v", dirErr)
	}

	if !ok {
		return "its project has no hooks daemon runtime directory"
	}

	if others := r.usedByOthers(v.l.name, dir); len(others) > 0 {
		return fmt.Sprintf("its project directory is also used by %s", strings.Join(others, ", "))
	}

	labels, err := sessprobe.LabelValues(r.ctx, r.deps.Runner, "ccy-session="+v.l.name, tokenLabel)
	if err != nil {
		return fmt.Sprintf("its container cannot be listed: %v", err)
	}

	if len(labels) != 1 {
		return fmt.Sprintf("it has %d running containers, not one", len(labels))
	}

	if !tokenName.MatchString(labels[0]) {
		return fmt.Sprintf("its container's %s label is empty or unusable", tokenLabel)
	}

	v.token = labels[0]

	ev, found, err := readEvidence(daemon, created, r.epoch(), evidenceHold)
	if err != nil {
		return fmt.Sprintf("its project's evidence cannot be read: %v", err)
	}

	if !found {
		return "its project has neither usage-snapshot.json nor stop-failures.json"
	}

	v.ev = ev
	r.limits(v)

	return ""
}

// limits decides whether the session is limited, and whether the limit is hard (E13).
func (r *runner) limits(v *view) {
	v.hard = v.ev.Limited
	v.reset = 0

	if v.ev.Limited {
		v.reset = v.ev.Reset
	}

	v.usage = "usage " + v.ev.Pct + "%"

	if verdict, ok := r.report.Token(v.token); ok && r.report.Usable() {
		if verdict.Stuck() {
			v.hard = true
			v.reset = max(v.reset, verdict.Reset)
		}

		soft := r.cfg.MoveAt < 100 && verdict.HasHighest && verdict.Highest >= r.cfg.MoveAt
		v.limited = v.hard || soft
		v.usage = verdict.Detail

		return
	}

	v.limited = v.hard
}
