// Package jobspec turns a job profile and a job record into the launch specification of a job seat
// (Plan 00029 Task 3.4), and checks a specification before any seat is started from it. It is
// data in, data out: it starts nothing, so every refusal is tested as data.
//
// Intended behaviour, each held by a test:
//
//   - S1. The seat's tools are an allowlist given as the --tools launch flag, which the seat cannot
//     change from inside; a tool the profile does not name is also denied by a managed deny file,
//     so it is absent twice over.
//   - S2. The seat sees the job file and the inputs read-only and one writable directory, the
//     job's own result directory; no state directory or file of Claude is mounted.
//   - S3. The seat has no network and its container is removed at exit.
//   - S4. The deny file is root-owned, mode 0444, in the managed settings directory, and denies
//     exactly the known tools the profile does not name.
//   - S5. Build refuses a profile or record that cannot make a safe spec, and derives the result
//     directory from the store and the id, never from what the record says. Check refuses any spec
//     that is not exactly what Build makes for that profile and record, with its own words for the
//     usual ways, and returns a Checked, the only thing a seat is started from.
//   - S6. The seat runs as a non-root user with every capability dropped, no new privileges, a
//     read-only root filesystem and memory and process limits.
//
// Until the host check of Task 3.5 shows the managed drop-in is read and an interactive seat
// honours --tools, S1 and S4 are claims: no seat is started anywhere before then. KnownTools lists
// the tools there are today; a tool Claude adds later is covered by --tools alone. The seat has no
// MCP servers because no Claude state is mounted.
package jobspec

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/jobs"
)

// Where a job seat sees its three paths.
const (
	JobFileDest = "/job/job-file"
	InputsDest  = "/job/inputs"
	ResultDest  = "/job/result"
)

// denyPath is the deny file's place: a drop-in beside the shipped managed settings, which keep
// their own file and their no-allow-rule test (Plan 00028). That the installed Claude Code reads
// a drop-in there is checked on a host with an engine (Task 3.5), not here.
const denyPath = "/etc/claude-code/managed-settings.d/50-job-deny.json"

const namePrefix = "ccy-job-"

// KnownTools are the built-in tools a profile may name and the deny file may deny.
var KnownTools = []string{
	"Bash", "Edit", "Glob", "Grep", "MultiEdit", "NotebookEdit", "Read", "Task", "WebFetch", "WebSearch", "Write",
}

// Profile is what kind of job a seat is for: its name and the tools it may use.
type Profile struct {
	Name  string
	Tools []string
}

// Mount is one path the seat sees.
type Mount struct {
	Source, Dest string
	ReadOnly     bool
}

// File is a file made in the container when it is made.
type File struct {
	Path, Content string
	Owner         int
	Mode          fs.FileMode
}

// Spec is everything a job seat is started from.
type Spec struct {
	Name         string
	Argv         []string
	Mounts       []Mount
	Network      string
	RemoveAtExit bool
	Deny         File
	User         string
	DropAllCaps  bool
	NoNewPrivs   bool
	ReadOnlyRoot bool
	Memory       string
	Pids         int
}

// Checked is a Spec that Check has accepted, the only form a seat is started from.
type Checked struct{ spec Spec }

// Spec is the accepted specification.
func (c Checked) Spec() Spec { return c.spec }

// Limits of a job seat: an unprivileged user and bounded memory and processes.
const (
	seatUser   = "65534:65534"
	seatMemory = "1g"
	seatPids   = 256
)

// Build is the spec of the seat for job rec, kept in the store at storeDir, under profile p.
func Build(storeDir string, p Profile, rec jobs.Record) (Spec, error) {
	if p.Name == "" {
		return Spec{}, errors.New("a job profile has no name")
	}
	if err := checkTools(p.Tools); err != nil {
		return Spec{}, err
	}
	if !jobs.ValidID(rec.ID) {
		return Spec{}, fmt.Errorf("%q is not a job id", rec.ID)
	}
	result := filepath.Join(storeDir, rec.ID, "result")
	if rec.ResultDir != result {
		return Spec{}, fmt.Errorf("the record of %s names the result directory %q, not its own %q", rec.ID, rec.ResultDir, result)
	}
	for what, path := range map[string]string{"job file": rec.JobFile, "inputs directory": rec.InputsDir, "result directory": result} {
		if !filepath.IsAbs(path) || strings.ContainsAny(path, ":,\n") {
			return Spec{}, fmt.Errorf("the %s %q is not an absolute path a mount can name", what, path)
		}
	}
	if result == rec.InputsDir {
		return Spec{}, errors.New("the result directory is the inputs directory")
	}
	deny, err := denyContent(p.Tools)
	if err != nil {
		return Spec{}, err
	}
	return Spec{
		Name: namePrefix + strings.TrimPrefix(rec.ID, "job-"),
		Argv: []string{"claude", "--tools", strings.Join(p.Tools, ",")},
		Mounts: []Mount{
			{Source: rec.JobFile, Dest: JobFileDest, ReadOnly: true},
			{Source: rec.InputsDir, Dest: InputsDest, ReadOnly: true},
			{Source: result, Dest: ResultDest},
		},
		Network:      "none",
		RemoveAtExit: true,
		Deny:         File{Path: denyPath, Content: deny, Owner: 0, Mode: 0o444},
		User:         seatUser, DropAllCaps: true, NoNewPrivs: true, ReadOnlyRoot: true,
		Memory: seatMemory, Pids: seatPids,
	}, nil
}

// Check accepts s only when it is exactly what Build makes for profile p and record rec, and says
// why when it is not: the specific refusals first, then any difference at all.
func Check(s Spec, storeDir string, p Profile, rec jobs.Record) (Checked, error) {
	want, err := Build(storeDir, p, rec)
	if err != nil {
		return Checked{}, err
	}
	if i := slices.Index(s.Argv, "--tools"); i < 0 || i+1 >= len(s.Argv) || s.Argv[i+1] != strings.Join(p.Tools, ",") {
		return Checked{}, fmt.Errorf("the seat's command line does not carry --tools %s, so it would have no allowlist", strings.Join(p.Tools, ","))
	}
	if s.Network != "none" {
		return Checked{}, fmt.Errorf("the seat's network is %q, not none", s.Network)
	}
	if !s.RemoveAtExit {
		return Checked{}, errors.New("the seat's container is not removed at exit")
	}
	if err = checkMounts(s.Mounts); err != nil {
		return Checked{}, err
	}
	if err = checkDeny(s.Deny, p.Tools); err != nil {
		return Checked{}, err
	}
	if !reflect.DeepEqual(s, want) {
		return Checked{}, fmt.Errorf("the spec differs from what a job seat is made with: %s", firstDifference(s, want))
	}
	return Checked{spec: s}, nil
}

// firstDifference names the first field in which two specs differ.
func firstDifference(got, want Spec) string {
	g, w := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := 0; i < g.NumField(); i++ {
		if !reflect.DeepEqual(g.Field(i).Interface(), w.Field(i).Interface()) {
			return g.Type().Field(i).Name
		}
	}
	return "no field"
}

func checkMounts(mounts []Mount) error {
	var writable []string
	for _, m := range mounts {
		if strings.Contains(m.Dest, ".claude") {
			return fmt.Errorf("%s mounts Claude's state into the seat", m.Dest)
		}
		if !m.ReadOnly {
			writable = append(writable, m.Dest)
		}
	}
	if len(writable) != 1 || writable[0] != ResultDest {
		return fmt.Errorf("the seat has writable mounts %v, want only %s", writable, ResultDest)
	}
	return nil
}

func checkDeny(f File, allowed []string) error {
	if f.Owner != 0 || f.Mode != 0o444 || !strings.HasPrefix(f.Path, "/etc/claude-code/") {
		return fmt.Errorf("the deny file %s must be root-owned, 0444 and in /etc/claude-code (owner %d, mode %o)", f.Path, f.Owner, f.Mode)
	}
	var doc struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(f.Content), &doc); err != nil {
		return fmt.Errorf("the deny file's content is not settings json: %w", err)
	}
	for _, name := range KnownTools {
		allows, denies := slices.Contains(allowed, name), slices.Contains(doc.Permissions.Deny, name)
		if allows && denies {
			return fmt.Errorf("the deny file denies %s, which the profile allows", name)
		}
		if !allows && !denies {
			return fmt.Errorf("the deny file does not deny %s, which the profile does not name", name)
		}
	}
	return nil
}

func checkTools(tools []string) error {
	if len(tools) == 0 {
		return errors.New("a job profile names no tools")
	}
	seen := map[string]bool{}
	for _, t := range tools {
		if !slices.Contains(KnownTools, t) {
			return fmt.Errorf("%q is not a tool a job profile may name", t)
		}
		if seen[t] {
			return fmt.Errorf("tool %s is named twice", t)
		}
		seen[t] = true
	}
	return nil
}

func denyContent(allowed []string) (string, error) {
	deny := []string{}
	for _, name := range KnownTools {
		if !slices.Contains(allowed, name) {
			deny = append(deny, name)
		}
	}
	raw, err := json.Marshal(map[string]any{"permissions": map[string]any{"deny": deny}})
	if err != nil {
		return "", fmt.Errorf("the deny file: %w", err)
	}
	return string(raw), nil
}
