package tokenfailover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const (
	limitedAt = 100
	busyAt    = 95
)

// Evidence is what a session's own project recorded since the session started (E10).
type Evidence struct {
	Limited bool
	Busy    bool
	Reset   int64
	// Pct is the highest live figure as text, "-" when no window counts.
	Pct string
}

// decodeObject reads one JSON object, its numbers kept as text.
func decodeObject(data []byte, what string) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%s is not JSON: %w", what, err)
	}

	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON object", what)
	}

	return obj, nil
}

// asString is the text of a JSON string, empty for anything else.
func asString(raw any) string {
	if text, ok := raw.(string); ok {
		return text
	}

	return ""
}

// asObject is a JSON object, nil for anything else.
func asObject(raw any) map[string]any {
	if obj, ok := raw.(map[string]any); ok {
		return obj
	}

	return nil
}

// asList is a JSON list, nil for anything else.
func asList(raw any) []any {
	if list, ok := raw.([]any); ok {
		return list
	}

	return nil
}

func numberOf(raw any, what string) (float64, error) {
	n, ok := raw.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s is not a number", what)
	}

	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%s is not a number", what)
	}

	return f, nil
}

// readOptional is a file's bytes, found false when it is not there.
func readOptional(path string) ([]byte, bool, error) {
	data, err := rootfs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}

	return data, true, nil
}

// readEvidence reads the usage snapshot and stop failures a project's hooks daemon keeps in dir:
// the windows observed at or after created (epoch seconds) with a reset still ahead of now, and
// an unresolved rate_limit failure recorded since created and within hold seconds (E10). Neither
// file is found false; a file that cannot be read is an error.
func readEvidence(dir string, created, now, hold int64) (Evidence, bool, error) {
	evidence := Evidence{Pct: "-"}

	snapshot, haveSnap, err := readOptional(filepath.Join(dir, "usage-snapshot.json"))
	if err != nil {
		return Evidence{}, false, err
	}

	if haveSnap {
		if err := evidence.readSnapshot(snapshot, created, now); err != nil {
			return Evidence{}, false, err
		}
	}

	failures, haveFails, err := readOptional(filepath.Join(dir, "stop-failures.json"))
	if err != nil {
		return Evidence{}, false, err
	}

	if haveFails {
		if err := evidence.readFailures(failures, created, now, hold); err != nil {
			return Evidence{}, false, err
		}
	}

	return evidence, haveSnap || haveFails, nil
}

func (e *Evidence) readSnapshot(data []byte, created, now int64) error {
	obj, err := decodeObject(data, "usage-snapshot.json")
	if err != nil {
		return err
	}

	best, bestReset, found := 0.0, 0.0, false

	for _, key := range []string{"five_hour", "seven_day"} {
		raw, present := obj[key]
		if !present || raw == nil {
			continue
		}

		w, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("usage-snapshot.json: %s is not an object", key)
		}

		pct, pctErr := numberOf(w["used_percentage"], key+" used_percentage")
		reset, resetErr := numberOf(w["resets_at"], key+" resets_at")
		observed, obsErr := numberOf(w["observed_at"], key+" observed_at")

		if err := errors.Join(pctErr, resetErr, obsErr); err != nil {
			return fmt.Errorf("usage-snapshot.json: %w", err)
		}

		if observed < float64(created) || reset <= float64(now) {
			continue
		}

		if !found || pct > best || pct == best && reset > bestReset {
			best, bestReset, found = pct, reset, true
		}
	}

	if !found {
		return nil
	}

	e.Pct = number(best)
	e.Reset = int64(bestReset)
	e.Limited = e.Limited || best >= limitedAt
	e.Busy = e.Busy || best >= busyAt

	return nil
}

func (e *Evidence) readFailures(data []byte, created, now, hold int64) error {
	obj, err := decodeObject(data, "stop-failures.json")
	if err != nil {
		return err
	}

	records, ok := obj["records"].([]any)
	if !ok {
		return errors.New("stop-failures.json has no records list")
	}

	for _, item := range records {
		rec, isObject := item.(map[string]any)
		if !isObject {
			return errors.New("stop-failures.json: a record is not an object")
		}

		if asString(rec["error"]) != "rate_limit" {
			continue
		}

		if resolved, has := rec["resolved_at"]; has && resolved != nil {
			continue
		}

		at, err := numberOf(rec["recorded_at"], "a rate_limit record's recorded_at")
		if err != nil {
			return fmt.Errorf("stop-failures.json: %w", err)
		}

		if at >= float64(created) && float64(now)-at <= float64(hold) {
			e.Limited, e.Busy = true, true
		}
	}

	return nil
}

// listed is one declared session and the tokens its declaration permits, in preference order. The
// tiers are the same tokens grouped as declared: a comma joins the tokens of one tier, and a token
// with no comma is a tier of its own.
type listed struct {
	name   string
	tokens []string
	tiers  [][]string
}

// sessionName is a ccy session (`ccy-...`) or a host cc seat (`cc-...`): both are declared a token
// list, and one line naming the other kind must not make the whole file unreadable
// (lts-agentic-ccy#222).
var sessionName = regexp.MustCompile(`^cc(?:y)?-[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// hostSeatPrefix starts the name of a seat that runs on the host: it has no container for the
// failover to move, no record of its own for the failover to rewrite and no tmux session for it
// to end, so a run never acts on one.
const hostSeatPrefix = "cc-"

const hostSeatWhy = "it is a host cc seat, which runs on the host with no container to move"

func isHostSeat(name string) bool { return strings.HasPrefix(name, hostSeatPrefix) }

// parseLists reads the token lists file (C2, E6): `<session> <token>...` lines, # comments.
func parseLists(data []byte) ([]listed, error) {
	var out []listed

	seen := map[string]bool{}

	for number, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		fields := strings.Split(line, " ")
		if len(fields) < 2 || !sessionName.MatchString(fields[0]) {
			return nil, fmt.Errorf("token lists line %d is not '<session> <token>...'", number+1)
		}

		tiers, tokens, err := parseTiers(fields[1:], number+1)
		if err != nil {
			return nil, err
		}

		if seen[fields[0]] {
			return nil, fmt.Errorf("token lists name %s twice", fields[0])
		}

		seen[fields[0]] = true
		out = append(out, listed{name: fields[0], tokens: tokens, tiers: tiers})
	}

	return out, nil
}

// parseTiers reads the tokens of one line: a comma joins the tokens of one tier, so a line with no
// comma reads exactly as it did before tiers, a tier per token. It returns the tiers and the tokens
// flat, both in the line's order.
func parseTiers(words []string, line int) ([][]string, []string, error) {
	var tiers [][]string

	for _, word := range words {
		tier := strings.Split(word, ",")

		for _, token := range tier {
			if !tokenName.MatchString(token) {
				return nil, nil, fmt.Errorf("token lists line %d names an unusable token %q", line, token)
			}
		}

		tiers = append(tiers, tier)
	}

	return tiers, Tokens(tiers), nil
}

// declaration is what the sessions play declared for one session (E23).
type declaration struct {
	dir     string
	running bool
	fresh   bool
	args    []string
}

// readDeclarations reads session-declarations.json (schema 1). why is empty when the file is
// usable; otherwise it says what is wrong, and every session is UNKNOWN (E23). A declaration
// choosing a conversation, or carrying a --token, makes the whole file unusable.
func readDeclarations(path string) (map[string]declaration, string) {
	data, found, err := readOptional(path)
	if err != nil {
		return nil, err.Error()
	}

	if !found {
		return nil, path + " is missing: the sessions play writes it"
	}

	obj, err := decodeObject(data, path)
	if err != nil {
		return nil, err.Error()
	}

	if schema, ok := obj["schema"].(json.Number); !ok || schema.String() != "1" {
		return nil, path + " is not a schema 1 declaration file"
	}

	sessions, ok := obj["sessions"].(map[string]any)
	if !ok {
		return nil, path + " is not a schema 1 declaration file"
	}

	out := map[string]declaration{}

	for name, raw := range sessions {
		if !sessionName.MatchString(name) {
			return nil, path + " declares an unusable session"
		}

		d, why := readDeclaration(name, raw)
		if why != "" {
			return nil, why
		}

		out[name] = d
	}

	return out, ""
}

func readDeclaration(name string, raw any) (declaration, string) {
	malformed := "the declaration of " + name + " is malformed"
	entry, ok := raw.(map[string]any)

	dir, dirOK := entry["dir"].(string)
	running, runningOK := entry["running"].(bool)
	fresh, freshOK := entry["fresh_if_no_conversation"].(bool)
	list, listOK := entry["args"].([]any)

	if !ok || !dirOK || !runningOK || !freshOK || !listOK || !strings.HasPrefix(dir, "/") {
		return declaration{}, malformed
	}

	args := make([]string, 0, len(list))

	for _, item := range list {
		text, isText := item.(string)
		if !isText || text == "--token" || strings.HasPrefix(text, "--token=") {
			return declaration{}, malformed
		}

		args = append(args, text)
	}

	if registry.Selectors(args).Count() > 0 {
		return declaration{}, "the declaration of " + name + " chooses a conversation"
	}

	return declaration{dir: filepath.Clean(dir), running: running, fresh: fresh, args: args}, ""
}
