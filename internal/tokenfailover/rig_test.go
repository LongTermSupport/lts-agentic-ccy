package tokenfailover

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// readyPane is a drawn, empty input box.
var readyPane = strings.Repeat("─", 60) + "\n❯ \n" + strings.Repeat("─", 60) + "\n"

// heldPane is the pane of a launcher that exited and holds its terminal open.
const heldPane = "ccy exited with status 1. Press Enter to close this session.\n"

// seat is one declared session of a rig.
type seat struct {
	name, dir string
	tokens    []string
}

// listedAs is a session's name in a list-sessions line: as tmux does, a held one is marked with
// a ':' only where the format asks whether its panes are over.
func (r *rig) listedAs(name, format string) string {
	if r.held[name] && strings.Contains(format, "pane_dead") {
		return ":" + name
	}

	return name
}

// rig is a failover run's whole world: a home directory, a scripted set of programs and a clock.
type rig struct {
	t          *testing.T
	home       string
	base       string
	clock      int64
	env        map[string]string
	fake       *execx.Fake
	store      *registry.Store
	seats      []seat
	tmux       map[string]string   // session name -> "<created> <path>"
	panes      map[string]string   // session name -> its pane
	held       map[string]bool     // session name -> every pane of it is over
	containers map[string][]string // label filter -> the ccy-token of each container
	usage      string              // when set, the report's text instead of the seats'
	pct        map[string]float64
	usageCode  int
	onRestore  func()
	onKill     func(name string)
	onCapture  func()
	onDeclare  func(args []string)
	lists      string // when set, the lists file's text instead of the seats'
	skipLists  bool   // no lists file at all
	interrupts chan os.Signal
	killed     []string
	restores   []bool
	declares   [][]string
	sleeps     []time.Duration
	alerts     []string // the text of each message sent to the team's coordinator
	alertFails bool     // teamchat refuses the message
	compactor  *fakeCompactor
	// ownCompactor leaves Deps.Compactor unset, so the run builds its production one.
	ownCompactor bool
	// closer, when set, is the compactor the run is given: the production Closer over the rig's tmux.
	closer *sessclose.Closer
	// weeklyReset is a token's seven-day reset, as RFC 3339 text; a token with none reports none.
	weeklyReset map[string]string
	// typed is what the run sent to a pane with send-keys: the text, and the key names.
	typed []string
	// alive and children answer for the processes of a pane; unset, a pane has none left.
	alive    func(pid int) (bool, error)
	children func(pid int) ([]int, error)
}

func newRig(t *testing.T) *rig {
	t.Helper()

	for _, dir := range []string{dirA, dirB} {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}

	home := t.TempDir()
	r := &rig{
		t: t, home: home, base: filepath.Join(home, ".local", "state", "ccy"), clock: now,
		env:        map[string]string{"HOME": home, "CCY_TOKEN_FAILOVER_COOLDOWN": "0", "CCY_TOKEN_FAILOVER_JITTER": "0"},
		fake:       &execx.Fake{},
		tmux:       map[string]string{},
		panes:      map[string]string{},
		held:       map[string]bool{},
		containers: map[string][]string{},
		interrupts: make(chan os.Signal, 1),
		compactor:  &fakeCompactor{},
	}
	r.store = registry.New(filepath.Join(r.base, "sessions"))
	r.script()

	return r
}

func (r *rig) must(err error) {
	r.t.Helper()

	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) tokenPool() string { return filepath.Join(r.home, ".claude-tokens", "ccy", "tokens") }

func (r *rig) put(path, text string) {
	r.t.Helper()
	writeFile(r.t, path, text)
}

// tokens makes each named token a usable file dated well ahead.
func (r *rig) tokens(names ...string) {
	for _, name := range names {
		r.put(filepath.Join(r.tokenPool(), name+".2027-06-01.token"), "")
	}
}

// usageDoc is a report listing every token a seat names at the given five-hour figures (10 by default).
func (r *rig) usageDoc(pct map[string]float64) string {
	seen := map[string]bool{}

	var entries []string

	for _, s := range r.seats {
		for _, token := range s.tokens {
			if seen[token] {
				continue
			}

			seen[token] = true

			figure, ok := pct[token]
			if !ok {
				figure = 10
			}

			entry := fmt.Sprintf(`{"name": %q, "status": "ok", "five_hour_pct": %v, "seven_day_pct": 5`, token, figure)

			var resets []string
			if figure >= 100 {
				resets = append(resets, `"five_hour": "`+ahead+`"`)
			}

			if weekly, has := r.weeklyReset[token]; has {
				resets = append(resets, `"seven_day": "`+weekly+`"`)
			}

			if len(resets) > 0 {
				entry += `, "resets": {` + strings.Join(resets, ", ") + `}`
			}

			entries = append(entries, entry+"}")
		}
	}

	if len(entries) == 0 {
		entries = append(entries, `{"name": "unused", "status": "ok", "five_hour_pct": 1, "seven_day_pct": 1}`)
	}

	return `{"schema": 1, "generated_at": "` + ahead + `", "tokens": [` + strings.Join(entries, ",") + `]}`
}

// setUsage makes the report list the seats' tokens at the given figures.
func (r *rig) setUsage(pct map[string]float64) { r.pct = pct }

// seat declares a session running on its first token: a record, a tmux session, a container
// of its own and one of its project, a quiet usage snapshot and a lists line.
func (r *rig) seat(name, dir string, tokens ...string) {
	r.t.Helper()
	r.seats = append(r.seats, seat{name: name, dir: dir, tokens: tokens})
	r.tokens(tokens...)

	r.must(r.store.Write(registry.Record{
		Name: name, Dir: dir, Launcher: "claude-yolo", Prefix: "ccy", Restore: true,
		Args: []string{"--token", tokens[0], "--no-ssh"},
	}))

	r.tmux[name] = fmt.Sprintf("%d:%s", now-3600, dir)
	r.panes[name] = readyPane
	r.containers["ccy-session="+name] = []string{tokens[0]}
	r.containers["ccy-project="+registry.ProjectName(dir)] = []string{tokens[0]}
	r.snapshot(dir, 10)
}

// snapshot writes the hooks daemon's usage snapshot of a project at a five-hour figure.
func (r *rig) snapshot(dir string, pct float64) {
	text := fmt.Sprintf(`{"five_hour": {"used_percentage": %v, "resets_at": %d, "observed_at": %d}}`, pct, now+3*3600, now-60)
	r.put(filepath.Join(dir, ".claude", "hooks-daemon", "untracked", "usage-snapshot.json"), text)
}

// writeInputs writes the lists file the sessions play would.
func (r *rig) writeInputs() {
	if r.skipLists {
		return
	}

	text := r.lists

	if text == "" {
		var lines []string

		for _, s := range r.seats {
			lines = append(lines, s.name+" "+strings.Join(s.tokens, " "))
		}

		text = strings.Join(lines, "\n") + "\n"
	}

	r.put(filepath.Join(r.base, "session-token-lists"), text)
}

// declare writes session-declarations.json for the seats it names, each running.
func (r *rig) declare(entries map[string]string) {
	var parts []string

	for name, dir := range entries {
		parts = append(parts, fmt.Sprintf(`%q: {"dir": %q, "running": true, "fresh_if_no_conversation": true, "args": ["--no-ssh"]}`, name, dir))
	}

	slices.Sort(parts)
	r.put(filepath.Join(r.base, "session-declarations.json"), `{"schema": 1, "sessions": {`+strings.Join(parts, ",")+`}}`)
}

// sessionList is the fake tmux's list-sessions output, in name order.
func (r *rig) sessionList(format string) string {
	names := make([]string, 0, len(r.tmux))
	for name := range r.tmux {
		names = append(names, name)
	}

	slices.Sort(names)

	var out strings.Builder

	for _, name := range names {
		fmt.Fprintf(&out, "%s:%s\n", r.listedAs(name, format), r.tmux[name])
	}

	return out.String()
}

// script wires every program the command runs to the rig's state.
func (r *rig) script() {
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "list-sessions"}, func(c execx.Cmd) (execx.Result, error) {
		return execx.Result{Stdout: []byte(r.sessionList(c.Args[len(c.Args)-1]))}, nil
	})
	// Which sessions hold only a failed start: here none does.
	r.fake.On([]string{"tmux", "-L", "ccy", "list-panes"}, execx.Result{})
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "capture-pane"}, func(c execx.Cmd) (execx.Result, error) {
		name := strings.TrimSuffix(strings.TrimPrefix(c.Args[len(c.Args)-1], "="), ":")

		if r.onCapture != nil {
			r.onCapture()
		}

		return execx.Result{Stdout: []byte(r.panes[name])}, nil
	})
	// An empty pane mode is a pane in its normal mode, not in a copy or choose mode.
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "display-message"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{Stdout: []byte("\n")}, nil
	})
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "send-keys"}, func(c execx.Cmd) (execx.Result, error) {
		r.typed = append(r.typed, c.Args[len(c.Args)-1])

		return execx.Result{}, nil
	})
	r.fake.OnFunc([]string{"tmux", "-L", "ccy", "kill-session"}, func(c execx.Cmd) (execx.Result, error) {
		name := strings.TrimPrefix(c.Args[len(c.Args)-1], "=")
		r.killed = append(r.killed, name)
		delete(r.tmux, name)
		delete(r.held, name)
		delete(r.containers, "ccy-session="+name)

		if r.onKill != nil {
			r.onKill(name)
		}

		return execx.Result{}, nil
	})
	r.fake.OnFunc([]string{"podman", "ps"}, func(c execx.Cmd) (execx.Result, error) {
		var out strings.Builder

		for _, arg := range c.Args {
			if filter, ok := strings.CutPrefix(arg, "label="); ok {
				for _, token := range r.containers[filter] {
					out.WriteString("c=" + token + "\n")
				}
			}
		}

		return execx.Result{Stdout: []byte(out.String())}, nil
	})
	// The installed launcher by its path: "ccy" is a shell alias, which the timer does not have.
	r.fake.OnFunc([]string{"/var/local/claude-yolo/claude-yolo", "--token-usage", "--json"}, func(execx.Cmd) (execx.Result, error) {
		doc := r.usage
		if doc == "" {
			doc = r.usageDoc(r.pct)
		}

		return execx.Result{Stdout: []byte(doc), ExitCode: r.usageCode}, nil
	})
	r.fake.OnFunc([]string{"systemctl", "--user", "start"}, func(c execx.Cmd) (execx.Result, error) {
		r.restores = append(r.restores, !slices.Contains(c.Args, "--no-block"))

		if r.onRestore != nil {
			r.onRestore()
		}

		return execx.Result{}, nil
	})
	r.scriptTeamchat()
	r.fake.OnFunc([]string{"ccy-sessions", "declare"}, func(c execx.Cmd) (execx.Result, error) {
		r.declares = append(r.declares, c.Args)

		if r.onDeclare != nil {
			r.onDeclare(c.Args)
		}

		return execx.Result{}, nil
	})
}

// scriptTeamchat answers the message to the team's coordinator: it keeps the text, or refuses it
// when the rig says the channel is down.
func (r *rig) scriptTeamchat() {
	r.fake.OnFunc([]string{"teamchat", "say", "--to-coordinator"}, func(c execx.Cmd) (execx.Result, error) {
		if r.alertFails {
			return execx.Result{ExitCode: 4, Stderr: []byte("homeserver unreachable")}, &execx.ExitError{Code: 4, Stderr: "homeserver unreachable"}
		}

		text, err := io.ReadAll(c.Stdin)
		if err != nil {
			r.t.Fatal(err)
		}

		r.alerts = append(r.alerts, string(text))

		return execx.Result{}, nil
	})
}

// result is one finished run.
type result struct {
	code  int
	lines []string
	err   string
}

// line is the output line of a session, or "" when none.
func (res result) line(session string) string {
	for _, l := range res.lines {
		if strings.HasPrefix(l, session+" ") {
			return l
		}
	}

	return ""
}

// run runs the command with the rig's world and arguments.
func (r *rig) run(args ...string) result {
	r.t.Helper()
	r.writeInputs()

	var out, errOut bytes.Buffer

	var compactor Compactor
	if !r.ownCompactor {
		compactor = r.compactor
	}

	if r.closer != nil {
		compactor = r.closer
	}

	deps := Deps{
		Lookup: func(key string) (string, bool) {
			value, ok := r.env[key]

			return value, ok
		},
		Runner: r.fake,
		Now:    func() time.Time { return time.Unix(r.clock, 0) },
		Sleep: func(_ context.Context, d time.Duration) error {
			r.sleeps = append(r.sleeps, d)
			r.clock += int64(d / time.Second)

			return nil
		},
		Alive: func(pid int) (bool, error) {
			if r.alive == nil {
				return false, nil
			}

			return r.alive(pid)
		},
		Children: func(pid int) ([]int, error) {
			if r.children == nil {
				return nil, nil
			}

			return r.children(pid)
		},
		Rand:       func(limit int64) (int64, error) { return limit - 1, nil },
		Stdin:      strings.NewReader(""),
		Stdout:     &out,
		Stderr:     &errOut,
		Interrupts: r.interrupts,
		Compactor:  compactor,
	}

	code := Main(context.Background(), deps, args)

	return result{code: code, lines: strings.Split(strings.TrimSpace(out.String()), "\n"), err: errOut.String()}
}

// tokenOf is the --token a seat's record names now.
func (r *rig) tokenOf(name string) string {
	r.t.Helper()

	rec, err := r.store.Get(name)
	r.must(err)

	names, malformed := tokenArgs(rec.Args)
	if malformed || len(names) != 1 {
		r.t.Fatalf("%s: tokens %v", name, names)
	}

	return names[0]
}
