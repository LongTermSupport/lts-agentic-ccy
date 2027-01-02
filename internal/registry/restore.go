package registry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
)

const (
	prefixCCY       = "ccy"
	flagSupervise   = "--supervise"
	flagNoSupervise = "--no-supervise"
	flagCompose     = "--compose"
	// ccy's --opencode and its short spelling (Plan 00215).
	flagOpencode      = "--opencode"
	flagOpencodeShort = "-oc"
	flagTeams         = "--teams"
	flagToken         = "--token"
)

// SupervisorPath is where a checkout ships the ccy supervisor, from its root.
const SupervisorPath = ".claude/ccy/claude-supervise.py"

// FlagFresh and FlagRebind are ccy's two words for one seated launch's conversation (issue 417):
// --fresh starts a new one instead of the seats' recorded one, and --rebind lets --resume <id>
// move the seats onto another. Neither is replayed by a restore.
const (
	FlagFresh  = "--fresh"
	FlagRebind = "--rebind"
)

// Class is what a restore does with one word of a recorded launch.
type Class string

// The classes of a launcher word, as lib/session-registry.bash names them.
const (
	// ClassDrop is a flag that is not replayed.
	ClassDrop Class = "drop"
	// ClassDropValue is a flag that is not replayed, with the word after it.
	ClassDropValue Class = "drop-value"
	// ClassKeepValue is a flag that is replayed with the word after it.
	ClassKeepValue Class = "keep-value"
	// ClassKeep is a flag that is replayed.
	ClassKeep Class = "keep"
	// ClassUnknown is a word the launcher's flag list does not name.
	ClassUnknown Class = "unknown"
)

// The four flag groups are one list with the launcher's parser: a value-taking flag consumes the
// NEXT word whatever it is.
var (
	dropFlags      = []string{"--rebuild", "--create-token", "--list-tokens", "--token-usage", "--custom", "--custom-docker", "--top", "--prevent", "--debug", "--headless", "--disable-custom-docker", "--ssh-agent", flagNoRestore, "--list-containers", "--stop-containers", "--help", "--version", "-h", "-v", "--build-lock", "--read-launch-config", "--write-launch-config", "--launch-network", "--check-token", "--check-network", "--claude-versions", "--remove-network", "--stop", "--secret-screen", "--checkout-file", "--checkout-files", "--private-mounts", "--compact-window", "--network-policy-file", "--image-exists", "--list-unattended", FlagFresh, FlagRebind}
	dropValueFlags = []string{"--update-token", "--export-token", "--connect", "--disconnect", "--prompt", "--run-for", "--until", flagCompose}
	keepValueFlags = []string{"--token", "--ssh-key", "--ssh-alias", "--network", "--engine", "--max-age", "--teams"}
	keepFlags      = []string{"--no-ssh", "--github-443", "--no-network", flagSupervise, flagNoSupervise, "--no-bus", flagOpencode, flagOpencodeShort, "--code-mode"}
)

// FlagClass classifies one launcher word.
func FlagClass(word string) Class {
	switch {
	case strings.HasPrefix(word, "--rebuild="), strings.HasPrefix(word, "--update-token="):
		return ClassDrop
	case strings.HasPrefix(word, "--teams="):
		return ClassKeep
	case slices.Contains(dropFlags, word):
		return ClassDrop
	case slices.Contains(dropValueFlags, word):
		return ClassDropValue
	case slices.Contains(keepValueFlags, word):
		return ClassKeepValue
	case slices.Contains(keepFlags, word):
		return ClassKeep
	}
	return ClassUnknown
}

// sessionID is a Claude Code session id: a UUID (lib/restart-request.bash's
// CCY_RESTART_SESSION_ID_PATTERN).
var sessionID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// SessionID is whether id is a Claude Code session id.
func SessionID(id string) bool { return sessionID.MatchString(id) }

// ResumeArgs is the arguments a restore or a team restart starts the launcher with, to resume
// the conversation id (Plan 00203 SPEC-team-add-and-restart C5): the recorded set with every
// conversation selector removed (-c, --continue, -r/--resume and their value, --session-id and
// its value, from either side of `--`, as the supervisor's relaunch does in
// lib/restart-request.bash), `--compose start` (compose outcome started or running: `up -d`
// leaves running services alone) or `--compose skip` (declined) for ccy when the record holds
// an outcome, `--supervise` for ccy when its checkout dir ships the supervisor (SupervisorPath,
// deployed by the hooks daemon) and the record says neither --supervise nor --no-supervise
// (without one ccy runs the session unsupervised, as a plain launch does; issue
// lts-agentic-ccy#63), then one `--resume <id>`. Never --continue: it takes the newest conversation
// in a transcript directory that several sessions share, and refuses one a stale background
// record holds (the continue-trap investigation). cc forwards every argument to claude and has
// no compose question, and --compose and --supervise are ccy's flags, so cc gets the resume
// only. A record with no outcome gets no --compose: the launcher then asks.
//
// After a recorded `--` every word is claude's, so ccy's flags go in before it, and a
// --supervise after it is claude's word rather than ccy's. --resume is claude's flag and
// reaches claude from either side, so it is appended.
func ResumeArgs(compose, prefix, dir string, args []string, id string) ([]string, error) {
	if !SessionID(id) {
		return nil, fmt.Errorf("refusing to resume '%s': it is not a Claude session id", id)
	}
	out, err := startArgs(compose, prefix, dir, args, false)
	if err != nil {
		return nil, err
	}
	return append(out, "--resume", id), nil
}

// FreshArgs is ResumeArgs without the resume: the arguments a restore starts a record marked
// fresh-if-no-conversation with when no conversation is recorded (Plan 00135 Phase 13). Every
// conversation selector is removed, so the session starts a new conversation, never the newest
// in the folder. A seated ccy record also gets --fresh, since a plain seated launch resumes the
// seats' recorded conversation (issue 417).
func FreshArgs(compose, prefix, dir string, args []string) ([]string, error) {
	return startArgs(compose, prefix, dir, args, true)
}

// startArgs is the restart arguments both start forms share; fresh adds --fresh to a seated ccy
// launch.
func startArgs(compose, prefix, dir string, args []string, fresh bool) ([]string, error) {
	if prefix == "" {
		return nil, errors.New("restore arguments need a launcher prefix")
	}
	if err := ReplayRefusal(Record{Prefix: prefix, Args: args}); err != nil {
		return nil, err
	}
	var ccyFlags []string
	if prefix == prefixCCY && compose != "" {
		composeFlags, err := ComposeArgs(compose)
		if err != nil {
			return nil, err
		}
		ccyFlags = composeFlags
	}
	args = withoutSelectors(prefix, args)
	if prefix == prefixCCY && !recordedSupervise(args) {
		shipped, err := supervisorShipped(dir)
		if err != nil {
			return nil, err
		}
		if shipped {
			ccyFlags = append(ccyFlags, flagSupervise)
		}
	}
	if prefix == prefixCCY && fresh && seated(args) {
		ccyFlags = append(ccyFlags, FlagFresh)
	}
	out := make([]string, 0, len(args)+len(ccyFlags)+2)
	afterDD := false
	for _, a := range args {
		if a == "--" && !afterDD {
			afterDD = true
			out = append(out, ccyFlags...)
			ccyFlags = nil
		}
		out = append(out, a)
	}
	return append(out, ccyFlags...), nil
}

// withoutSelectors is args with claude's conversation selectors removed. Before `--` a ccy flag
// that takes a value consumes the next word, as the launcher's parser does, so `--token -c`
// keeps its token; cc has no flags of its own that take a value. The one-shot conversation
// choices go too: --fresh (ccy's and cc's, issue 444) and ccy's --rebind. A bare --resume or -r
// (the picker) takes the next word only when it is not a flag.
func withoutSelectors(prefix string, args []string) []string {
	out := make([]string, 0, len(args))
	keepNext, dropNext, resumeValue, afterDD := false, false, false, false
	for _, w := range args {
		if resumeValue {
			resumeValue = false
			dropNext = selectorValue(w)
		}
		switch {
		case dropNext:
			dropNext = false
			continue
		case keepNext:
			keepNext = false
			out = append(out, w)
			continue
		case w == "--" && !afterDD:
			afterDD = true
			out = append(out, w)
			continue
		case prefix == prefixCCY && !afterDD && takesValue(w):
			keepNext = true
			out = append(out, w)
			continue
		case !afterDD && (w == FlagFresh || prefix == prefixCCY && w == FlagRebind):
			continue
		}
		switch selectorOf(w).kind {
		case selectorAlone:
		case selectorMaybeValue:
			resumeValue = true
		case selectorWithValue:
			dropNext = true
		case selectorNone:
			out = append(out, w)
		}
	}
	return out
}

// seated is whether a ccy launch's own words (before `--`) name --teams; a flag that takes a
// value consumes the next word, as the launcher's parser does.
func seated(args []string) bool {
	for i := 0; i < len(args); i++ {
		w := args[i]
		switch {
		case w == "--":
			return false
		case w == flagTeams, strings.HasPrefix(w, flagTeams+"="):
			return true
		case takesValue(w):
			i++
		}
	}
	return false
}

// Selection is what claude's arguments select as the conversation (issue 417): --continue, the
// bare --resume picker, --resume <id> or --session-id <id>, each read by selectorOf.
type Selection struct {
	Continue  bool
	Picker    bool
	Resume    string
	SessionID string
}

// Count is how many selectors the arguments give.
func (s Selection) Count() int {
	n := 0
	for _, on := range []bool{s.Continue, s.Picker, s.Resume != "", s.SessionID != ""} {
		if on {
			n++
		}
	}
	return n
}

// WithoutPicker is args less every bare --resume (or -r), the flag that opens Claude Code's
// picker; one that carries a conversation id stays, and so does every other argument and every
// value a selector takes.
func WithoutPicker(args []string) []string {
	var kept []string

	for i := 0; i < len(args); i++ {
		read := selectorOf(args[i])

		switch {
		case read.kind == selectorMaybeValue && i+1 < len(args) && selectorValue(args[i+1]):
			kept = append(kept, args[i], args[i+1])
			i++
		case read.kind == selectorMaybeValue:
			// A bare flag: dropped.
		case read.kind == selectorWithValue && i+1 < len(args):
			kept = append(kept, args[i], args[i+1])
			i++
		default:
			kept = append(kept, args[i])
		}
	}

	return kept
}

// Selectors is the selection of claude's own arguments (no ccy flag among them): a bare --resume
// or -r is the picker unless the next word is its id, as in withoutSelectors.
func Selectors(args []string) Selection {
	var s Selection
	for i := 0; i < len(args); i++ {
		read := selectorOf(args[i])
		switch read.kind {
		case selectorAlone:
			switch {
			case read.resumes:
				s.Resume = read.id
			case read.continues:
				s.Continue = true
			default:
				s.SessionID = read.id
			}
		case selectorMaybeValue:
			if i+1 < len(args) && selectorValue(args[i+1]) {
				i++
				s.Resume = args[i]
			} else {
				s.Picker = true
			}
		case selectorWithValue:
			if i+1 < len(args) {
				i++
				s.SessionID = args[i]
			}
		case selectorNone:
		}
	}
	return s
}

// takesValue is whether a ccy flag consumes the next word.
func takesValue(w string) bool {
	c := FlagClass(w)
	return c == ClassKeepValue || c == ClassDropValue
}

// selector is what a word is as one of claude's conversation selectors.
type selector int

const (
	selectorNone       selector = iota // not a selector
	selectorAlone                      // -c, --continue, --resume=<id>, --session-id=<id>
	selectorMaybeValue                 // -r, --resume: the next word is its id unless it is a flag
	selectorWithValue                  // --session-id: the next word is its id
)

// selectorWord is one word read as a conversation selector: what it is, whether it is -c or
// --continue (continues), and for --resume=<id> (resumes) or --session-id=<id> the id it names.
type selectorWord struct {
	kind      selector
	resumes   bool
	continues bool
	id        string
}

// selectorOf is the one reader of claude's conversation selectors (rule project_selector_parse).
func selectorOf(w string) selectorWord {
	if id, ok := strings.CutPrefix(w, "--resume="); ok {
		return selectorWord{kind: selectorAlone, resumes: true, id: id}
	}
	if id, ok := strings.CutPrefix(w, "--session-id="); ok {
		return selectorWord{kind: selectorAlone, id: id}
	}
	switch w {
	case "-c", "--continue":
		return selectorWord{kind: selectorAlone, continues: true}
	case "-r", "--resume":
		return selectorWord{kind: selectorMaybeValue}
	case "--session-id":
		return selectorWord{kind: selectorWithValue}
	}
	return selectorWord{kind: selectorNone}
}

// selectorValue is whether the word after a bare -r or --resume is its id: only when it is not a
// flag, since a bare one opens the picker (fedora-desktop#411).
func selectorValue(next string) bool {
	return !strings.HasPrefix(next, "-")
}

// ComposeArgs is the --compose flag a compose outcome maps to (a record's compose=, never empty).
func ComposeArgs(outcome string) ([]string, error) {
	switch outcome {
	case "started", "running":
		return []string{flagCompose, "start"}, nil
	case "declined":
		return []string{flagCompose, "skip"}, nil
	}
	return nil, fmt.Errorf("compose outcome '%s' is not one of %s", outcome, strings.Join(composeOutcomes, " "))
}

// supervisorShipped is whether the checkout dir ships the supervisor as a regular file, as
// ccy-start-claude looks for it. A checkout that is no directory cannot be looked in, and any
// other failure to look is an error; only its absence is "no", and a file where one of the
// supervisor's directories should be is an absence (the checkout ships none).
func supervisorShipped(dir string) (bool, error) {
	if dir == "" {
		return false, errors.New("a ccy record with no checkout cannot be told whether it ships the supervisor")
	}
	top, err := os.Stat(dir)
	switch {
	case err == nil && !top.IsDir():
		return false, fmt.Errorf("could not look for the supervisor in the checkout %s: it is not a directory", dir)
	case err != nil && !fsx.Absent(err):
		return false, fmt.Errorf("could not look for the supervisor in the checkout %s: %w", dir, err)
	}
	path := filepath.Join(dir, SupervisorPath)
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("could not look for the supervisor in the checkout %s: %w", dir, err)
	}
	return info.Mode().IsRegular(), nil
}

// recordedSupervise says whether the recorded words already carry a supervise choice before
// any `--`.
func recordedSupervise(args []string) bool {
	_, said := supervisedChoice(args)
	return said
}

// ResumeID is the conversation id the launch resumes: the value of --resume <id>, --resume=<id>
// or -r <id>; empty for --continue, no flag, or a bare --resume or -r (the picker), whose next
// word is its id only when it is not a flag, as in withoutSelectors (fedora-desktop#411). The
// selectors are read by selectorOf, so the two cannot disagree. A ccy flag that takes a value
// consumes the next word, as the launcher's parser does, so `--token -r` names a token, not a
// resume, and --session-id's value is its own.
func ResumeID(args []string) string {
	id, skip, afterDD := "", false, false
	for i := 0; i < len(args); i++ {
		word := args[i]
		switch {
		case skip:
			skip = false
		case word == "--":
			afterDD = true
		default:
			id, skip = resumeWord(args, &i, id, afterDD)
		}
	}
	return id
}

// resumeWord reads the word args[*i] for ResumeID: the id so far, as that word leaves it, and
// whether the next word is another flag's value. A --resume or -r with its id moves *i past it.
func resumeWord(args []string, i *int, id string, afterDD bool) (string, bool) {
	word := args[*i]
	read := selectorOf(word)
	switch read.kind {
	case selectorAlone:
		if read.resumes {
			return read.id, false
		}
		return id, false
	case selectorMaybeValue:
		if *i+1 < len(args) && selectorValue(args[*i+1]) {
			*i++
			return args[*i], false
		}
		return "", false
	case selectorWithValue:
		return id, true
	case selectorNone:
	}
	return id, !afterDD && takesValue(word)
}

// Opencode reports whether a ccy record's launch ran opencode instead of Claude Code: ccy's
// --opencode or -oc (Plan 00215), an option of ccy's own, so only before a bare "--". Such a
// session carries no bus kit and no supervisor, and has no Claude conversation to resume.
func Opencode(prefix string, args []string) bool {
	if prefix != prefixCCY {
		return false
	}
	for _, word := range args {
		switch word {
		case "--":
			return false
		case flagOpencode, flagOpencodeShort:
			return true
		}
	}
	return false
}

// Supervised is whether a ccy supervisor carries the session on after a compaction, which is
// whether a restore of the record runs it supervised. Only ccy has one. The last of --supervise
// and --no-supervise before `--` wins, as in the launcher's flat loop; a record that says
// neither runs supervised only where its checkout dir ships the supervisor (SupervisorPath), as
// startArgs decides, so the answer here and the restore's launch agree (issue
// lts-agentic-ccy#64). A record with no checkout and no choice cannot be told: an error.
func Supervised(prefix, dir string, args []string) (bool, error) {
	if prefix != prefixCCY {
		return false, nil
	}
	if choice, said := supervisedChoice(args); said {
		return choice, nil
	}
	return supervisorShipped(dir)
}

// SupervisorMissing is whether a ccy record asks for the supervisor (the last of --supervise and
// --no-supervise before `--` is --supervise) in a checkout that ships none: the start refuses it,
// the file being deployed by the hooks daemon (issue lts-agentic-ccy#63). A record that says
// neither runs supervised only where the checkout ships one, so it is never missing it.
func SupervisorMissing(prefix, dir string, args []string) (bool, error) {
	if prefix != prefixCCY {
		return false, nil
	}
	if choice, said := supervisedChoice(args); !said || !choice {
		return false, nil
	}
	shipped, err := supervisorShipped(dir)
	if err != nil {
		return false, err
	}
	return !shipped, nil
}

// supervisedChoice is the record's own --supervise or --no-supervise (the last before `--`),
// and whether it says one.
func supervisedChoice(args []string) (choice, said bool) {
	for _, word := range args {
		if word == "--" {
			break
		}
		switch word {
		case flagSupervise:
			choice, said = true, true
		case flagNoSupervise:
			choice, said = false, true
		}
	}
	return choice, said
}

// ExitUnattendedStop is the launcher's status when a launch nobody attends (a restore, a
// restart's relaunch, a headless launch) stops where only a person could go on
// (CCY_EXIT_UNATTENDED_STOP, ccy_unattended_stop in lib/unattended-stop.bash). No session
// started, so the trampoline keeps its record, and the launcher has written why to the
// session's stop file (StopFile).
const ExitUnattendedStop = 88

// StopEnv names the stop file a launcher is given by its trampoline.
const StopEnv = "CCY_UNATTENDED_STOP_FILE"

// stoppedDir is the directory beside the registry that holds the stop files.
const stoppedDir = "stopped"

// stopPath is the stop file of the session named name whose record is at recordPath, spelled as
// the trampoline spells it: <registry>/../stopped/<session name>, beside the registry, never in
// it (every file in the registry is read as a record). It is keyed by the session's name, as
// ReadStop reads it, never by the record file's, which a record edited by hand need not share
// (fedora-desktop#401).
func stopPath(recordPath, name string) string {
	return filepath.Dir(recordPath) + "/../" + stoppedDir + "/" + name
}

// StopFile is the file holding why the latest start of the session named in the registry regdir
// stopped where nobody could answer: "<reason> <sentence>", written by the launcher, cleared by
// the trampoline when the session is next started.
func StopFile(regdir, name string) string {
	return filepath.Join(filepath.Dir(regdir), stoppedDir, name)
}

// stopReason is a stop file's reason word: lower-case letters, digits and hyphens.
var stopReason = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Stop is why a session's latest start stopped where nobody could answer.
type Stop struct {
	Reason   string // one word, as verify-restore prints it
	Sentence string // what a person must do
}

// ErrBadStop is a stop file that is not "<reason> <sentence>" on one line.
var ErrBadStop = errors.New("is not one line of a reason word and a sentence")

// ReadStop reads the session's stop file: found false when there is none.
func ReadStop(regdir, name string) (Stop, bool, error) {
	file := StopFile(regdir, name)
	raw, err := os.ReadFile(filepath.Clean(file))
	if errors.Is(err, os.ErrNotExist) {
		return Stop{}, false, nil
	}
	if err != nil {
		return Stop{}, false, fmt.Errorf("could not read the stop file %s: %w", file, err)
	}
	line, rest, _ := strings.Cut(string(raw), "\n")
	reason, sentence, _ := strings.Cut(line, " ")
	if !stopReason.MatchString(reason) || strings.TrimSpace(rest) != "" {
		return Stop{}, false, fmt.Errorf("the stop file %s %w", file, ErrBadStop)
	}
	return Stop{Reason: reason, Sentence: sentence}, true, nil
}

// keptDir is the directory beside the registry whose files, one a session name, tell that
// session's trampoline to leave its record.
const keptDir = "kept"

// keptPath is the mark of the session named name whose record is at recordPath, spelled as the
// trampolines spell it.
func keptPath(recordPath, name string) string {
	return filepath.Dir(recordPath) + "/../" + keptDir + "/" + name
}

// MarkKept tells the trampoline of the session named name to leave its record when its launcher
// returns: for a close that ended the session while its pane still waits for an answer. The mark
// is an empty file the next start of the name clears, so one left behind by a record removed
// some other way changes nothing.
func (s *Store) MarkKept(name string) error {
	if err := validName(name); err != nil {
		return err
	}
	dir := filepath.Join(filepath.Dir(s.dir), keptDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	return fsx.WriteAtomic(filepath.Join(dir, name), "kept-record mark", nil, 0o600)
}

// Trampoline is the `bash -c` string the tmux pane of a session started again from its record
// runs (a restore's start, a restart's relaunch), the session named name and its record the file
// at recordPath. It clears the session's stop file, runs the launcher (the pane's remaining
// arguments) with StopEnv naming it, and removes the record only when the launcher returns
// success and no close marked it kept (MarkKept). Any failure keeps the record and holds the
// window saying so: nobody may be watching,
// and the record is what starts the session next time. The last line is what reads a held pane
// (screen.EndedText), kept short so it does not wrap; ExitUnattendedStop has its own
// (screen.UnattendedStopText). A session killed, as a reboot kills it, never gets here, so its
// record stays.
//
// The bash twin (ccy_registry_trampoline) starts a new session, with a person there to read the
// failure, and removes its record on every status but ExitUnattendedStop.
func Trampoline(recordPath, name, prefix string) string {
	shown := formatInSingleQuotes(prefix)
	again := shown + `: once the cause is put right, restore it with: ccy-sessions restore ` +
		formatInSingleQuotes(shellword.Quote(name)) + `\n`
	stop := shellword.Quote(stopPath(recordPath, name))
	kept := shellword.Quote(keptPath(recordPath, name))
	// The mark goes before the held lines, so a tmux that refuses it says so above them. Only a
	// trampoline that is the pane's own process marks it: run from inside another pane it would
	// mark a session that goes on.
	ended := `[ -z "${TMUX_PANE-}" ] || [ "$(tmux display-message -p -t "$TMUX_PANE" "#{pane_pid}")" != "$$" ] || tmux set-option -p -t "$TMUX_PANE" ` +
		screen.EndedOption + ` 1; `
	return `rm -f -- ` + stop + ` ` + kept + `; ` + StopEnv + `=` + stop + ` "$@"; rc=$?; if [ "$rc" -eq 0 ]; then [ -e ` + kept + ` ] || rm -f -- ` +
		shellword.Quote(recordPath) + `; exit 0; fi; ` + ended + `if [ "$rc" -eq ` + strconv.Itoa(ExitUnattendedStop) +
		` ]; then printf '\n` + again + shown + `: ` + screen.UnattendedWhyText + `\n` + shown + ` ` + screen.UnattendedStopText + ` ` +
		screen.EndedText + `\n'; else printf '\n` + again + shown + `: ` + screen.KeptText + `\n` + shown + ` exited with status %s. ` +
		screen.EndedText + `\n' "$rc"; fi; read -r; exit "$rc"`
}

// formatInSingleQuotes makes s safe to splice into a single-quoted printf format: printf's own
// escapes (backslash, percent) are doubled so it prints s literally, then the single quote,
// the one character a single-quoted shell word cannot hold, is closed, escaped and reopened.
func formatInSingleQuotes(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", "%%")
	return strings.ReplaceAll(s, "'", `'\''`)
}

// Problem is a record file that could not be read, with the reader's reason.
type Problem struct {
	File string
	Err  error
}

// Reading is every record in the registry, with the reason each unreadable one was left out.
// Files[i] is the file Records[i] was read from: a record's name= is not held to its file's
// name, so a caller that removes a record removes that file (RemoveFile).
type Reading struct {
	Records  []Record
	Files    []string
	Problems []Problem
}

// RemoveFile deletes one file of the registry by its path, as ReadAll gave it. A path that is
// not directly in the registry directory is refused, so nothing else can be removed through it.
func (s *Store) RemoveFile(path string) error {
	clean := filepath.Clean(path)
	if filepath.Dir(clean) != filepath.Clean(s.dir) {
		return fmt.Errorf("%s is not a record in the session registry %s; nothing was removed", path, s.dir)
	}
	return fsx.RemoveIfPresent(clean)
}

// FilesOf is every file of the reading that answers to the session name, as the restore names
// records: a readable record by its name=, an unreadable one by its file's name.
func (r Reading) FilesOf(name string) []string {
	var files []string
	for i, rec := range r.Records {
		if rec.Name == name {
			files = append(files, r.Files[i])
		}
	}
	for _, p := range r.Problems {
		if filepath.Base(p.File) == name {
			files = append(files, p.File)
		}
	}
	return files
}

// Find is the one record of the session name and the file it was read from. No record is
// ErrNoRecord; an unreadable one answering by its file's name is its reader's error; two are
// refused, since which of them the session is cannot be told.
func (s *Store) Find(name string) (Record, string, error) {
	reading, err := s.ReadAll()
	if err != nil {
		return Record{}, "", err
	}
	files := reading.FilesOf(name)
	switch len(files) {
	case 0:
		return Record{}, "", fmt.Errorf("session %s has no record in %s: %w", name, s.dir, ErrNoRecord)
	case 1:
	default:
		return Record{}, "", fmt.Errorf("more than one record answers to %s (%s), so which is the session's cannot be told: remove the wrong one",
			name, strings.Join(files, ", "))
	}
	for i, file := range reading.Files {
		if file == files[0] {
			return reading.Records[i], file, nil
		}
	}
	for _, p := range reading.Problems {
		if p.File == files[0] {
			return Record{}, "", p.Err
		}
	}
	return Record{}, "", fmt.Errorf("session %s has no record in %s: %w", name, s.dir, ErrNoRecord)
}

// Raw is the bytes of the session's record file, for a caller that keeps them to put back whole
// (PutRaw). A session with no record is ErrNoRecord.
func (s *Store) Raw(name string) ([]byte, error) {
	if err := validName(name); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(s.dir, name)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("session %s has no record in %s: %w", name, s.dir, ErrNoRecord)
	}
	if err != nil {
		return nil, fmt.Errorf("session record %s cannot be read: %w", name, err)
	}
	return raw, nil
}

// PutRaw writes the session's record file from bytes Raw gave, whole then renamed into place.
func (s *Store) PutRaw(name string, raw []byte) error {
	if err := validName(name); err != nil {
		return err
	}
	return fsx.WriteAtomic(filepath.Join(s.dir, name), "session record", raw, 0o600)
}

// RemoveSession removes every record of the ended session name, each by the file it was read
// from: a session that has ended has no record to keep, and one left behind is a stale record the
// next restore fails on. A session with no record is not an error.
func (s *Store) RemoveSession(name string) error {
	reading, err := s.ReadAll()
	if err != nil {
		return err
	}
	for _, file := range reading.FilesOf(name) {
		if err := s.RemoveFile(file); err != nil {
			return err
		}
	}
	return nil
}

// ReadAll reads every record in byte order of file name, skipping writes in flight, and keeps
// the reason each unreadable record failed, so a restore can report it and count it as a
// failure. An absent registry directory is an empty registry.
func (s *Store) ReadAll() (Reading, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return Reading{}, nil
	}
	if err != nil {
		return Reading{}, fmt.Errorf("could not list the session registry %s: %w", s.dir, err)
	}
	var out Reading
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") {
			continue
		}
		file := filepath.Join(s.dir, e.Name())
		rec, readErr := ReadFile(file)
		if readErr != nil {
			out.Problems = append(out.Problems, Problem{File: file, Err: readErr})
			continue
		}
		out.Records = append(out.Records, rec)
		out.Files = append(out.Files, file)
	}
	return out, nil
}
