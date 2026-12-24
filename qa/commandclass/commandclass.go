// Package commandclass is the gate for machine-only command names (fedora-desktop Plan 00286,
// Defence Before Fix), for the commands the ccy image installs: every command the Dockerfile puts
// into a PATH directory declares who calls it (HUMAN, MACHINE or BOTH) in TablePath, and a MACHINE
// command on PATH is named `_<family>-<name>`, so a person's tab completion offers only the
// commands a person types.
//
// The class of a command cannot be decided mechanically, so a person declares it in the table;
// the gate makes the declaration mandatory and holds the name to it. It finds the installs it can
// read from the Dockerfile (Discover) and fails when:
//
//   - an install onto PATH has no row (an undeclared command);
//   - a row names no install the gate found and is not marked as linked at run time (a stale
//     row, such as a command renamed without its row);
//   - a MACHINE row on PATH is not named `_<family>-` and carries no exemption;
//   - a HUMAN or BOTH row is named with a leading `_`;
//   - a package a global npm install in the Dockerfile installs has no line in NpmTablePath,
//     which declares the commands each package puts on PATH, or a line names a package no
//     global npm install installs (each declared command is then an install like any other);
//   - a row's runtime column names a file that does not exist or does not hold the row's path,
//     so a row is marked as linked at run time only by a program that links it.
//
// A Dockerfile `for` loop over literal words is expanded. A dest whose name the gate cannot
// resolve (a loop over a variable) is matched by its text, so its row names the template. Off PATH
// nothing is held.
//
// A global npm install lists its packages literally: a word holding a shell variable is refused,
// except a whole double-quoted "name@${VAR}" or "name@$VAR" (scoped or not) whose name is literal.
// The gate does not check the variable's value, so the version could be a URL, an npm: alias or a
// git source. The build argument is to be pinned where it is set (an ARG default or a pinned
// step), so a reader of the Dockerfile still sees the version.
package commandclass

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/buildercontext"
)

// TablePath is the class table, from the repository root.
const TablePath = "qa/command-classes.tsv"

// Dockerfile is the image's Dockerfile, from the repository root.
const Dockerfile = buildercontext.DockerfilePath

// Class is who calls a command.
type Class string

// The classes a row declares.
const (
	// Human is a command a person, or an agent from its instructions or --help, types.
	Human Class = "HUMAN"
	// Machine is a command only programs call.
	Machine Class = "MACHINE"
	// Both is a command a person types and programs call.
	Both Class = "BOTH"
)

// ImagePrefix starts every row's path: the table has the form of fedora-desktop's, whose other
// rows are host paths, and the mark keeps an image path from being read as a host one.
const ImagePrefix = "image:"

// Row is one installed command.
type Row struct {
	// Path is ImagePrefix and the absolute path the command lands at in the image.
	Path  string
	Class Class
	// Family is the human command a helper serves (ccy, teamchat), fd for none; "" for `-`.
	Family string
	// Exempt is why a MACHINE command keeps a name without `_`; "" for `-`.
	Exempt string
	// Runtime names the file of the program that links the command at run time, which the gate
	// cannot discover from the Dockerfile; "" for `-`.
	Runtime string
	// Line is the row's line in the table.
	Line int
}

const columns = 5

var familyShape = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Parse reads the table strictly: every line that is not blank and not a # comment is a row of
// exactly five tab-separated columns (path, class, family, exempt, runtime; `-` for none), and
// no path is listed twice. Any other line is an error naming it.
func Parse(text string) ([]Row, error) {
	var rows []Row
	seen := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		row, err := parseRow(line, n)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", TablePath, n, err)
		}
		if first, dup := seen[row.Path]; dup {
			return nil, fmt.Errorf("%s line %d: %s is already listed on line %d", TablePath, n, row.Path, first)
		}
		seen[row.Path] = n
		rows = append(rows, row)
	}
	return rows, nil
}

func parseRow(line string, n int) (Row, error) {
	cols := strings.Split(line, "\t")
	if len(cols) != columns {
		return Row{}, fmt.Errorf("want %d tab-separated columns (path, class, family, exempt, runtime), got %d: %q", columns, len(cols), line)
	}
	for i, c := range cols {
		if strings.TrimSpace(c) == "" {
			return Row{}, fmt.Errorf("column %d is empty; write - for none", i+1)
		}
	}
	row := Row{Path: cols[0], Class: Class(cols[1]), Family: dash(cols[2]), Exempt: dash(cols[3]), Runtime: dash(cols[4]), Line: n}
	if err := checkPath(row.Path); err != nil {
		return Row{}, err
	}
	switch row.Class {
	case Human, Both:
	case Machine:
		if row.Family == "" {
			return Row{}, fmt.Errorf("%s is MACHINE and names no family; use fd for a helper of no family", row.Path)
		}
	default:
		return Row{}, fmt.Errorf("class %q is not HUMAN, MACHINE or BOTH", cols[1])
	}
	if row.Family != "" && !familyShape.MatchString(row.Family) {
		return Row{}, fmt.Errorf("family %q is not a lower-case name", row.Family)
	}
	return row, nil
}

func dash(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

func checkPath(p string) error {
	abs, image := strings.CutPrefix(p, ImagePrefix)
	switch {
	case !image || !strings.HasPrefix(abs, "/"):
		return fmt.Errorf("path %s is not %s and absolute", p, ImagePrefix)
	case strings.HasSuffix(abs, "/"):
		return fmt.Errorf("path %s names a directory, not a command", p)
	case path.Clean(abs) != abs:
		return fmt.Errorf("path %s is not clean", p)
	}
	return nil
}

// Name is the command's name: the last element of its path.
func (r Row) Name() string { return path.Base(r.Path) }

// Result is the gate's verdict: each finding as one line, and how many of the rows the gate can
// discover were matched to an install it found.
type Result struct {
	Findings []string
	// Matched is the rows matched to an install found; Discoverable is the rows not marked as
	// linked at run time.
	Matched, Discoverable int
}

// Check holds every install to its row and every row to its name.
func Check(rows []Row, installs []Install) Result {
	var res Result
	byPath := make(map[string]Row, len(rows))
	for _, r := range rows {
		byPath[r.Path] = r
	}
	found := make(map[string]bool, len(installs))
	for _, in := range installs {
		found[in.Path] = true
		if _, ok := byPath[in.Path]; !ok {
			res.Findings = append(res.Findings, fmt.Sprintf(
				"%s (%s): installed onto PATH but not in %s; add its row and declare HUMAN, MACHINE or BOTH",
				in.Path, in.Source, TablePath))
		}
	}
	for _, r := range rows {
		if r.Runtime == "" {
			res.Discoverable++
			if found[r.Path] {
				res.Matched++
			} else {
				res.Findings = append(res.Findings, fmt.Sprintf(
					"%s: no install of it was found (%s line %d); remove the row, rename it with its command, or name the program that links it at run time",
					r.Path, TablePath, r.Line))
			}
		}
		if msg := nameProblem(r); msg != "" {
			res.Findings = append(res.Findings, fmt.Sprintf("%s: %s (%s line %d)", r.Path, msg, TablePath, r.Line))
		}
	}
	return res
}

// CheckRuntime proves each runtime column true: the file it names is in the tree and holds the
// row's path literally, so a row cannot be marked as linked at run time by a program that does
// not link it, and a renamed link leaves its row reported.
func CheckRuntime(fsys fs.FS, rows []Row) ([]string, error) {
	var findings []string
	for _, r := range rows {
		if r.Runtime == "" {
			continue
		}
		body, err := fs.ReadFile(fsys, r.Runtime)
		if errors.Is(err, fs.ErrNotExist) {
			findings = append(findings, fmt.Sprintf("%s: the runtime column names %s, which does not exist (%s line %d)",
				r.Path, r.Runtime, TablePath, r.Line))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the runtime column of %s: %w", r.Path, err)
		}
		linked := strings.TrimPrefix(r.Path, ImagePrefix)
		// It must end where a name ends, so /usr/local/bin/x-renamed does not link /usr/local/bin/x.
		if !regexp.MustCompile(regexp.QuoteMeta(linked) + `(?:[^A-Za-z0-9_.-]|$)`).Match(body) {
			findings = append(findings, fmt.Sprintf(
				"%s: the runtime column names %s, which does not link %s; name the program that does, or remove the row (%s line %d)",
				r.Path, r.Runtime, linked, TablePath, r.Line))
		}
	}
	return findings, nil
}

func nameProblem(r Row) string {
	name := r.Name()
	switch {
	case r.Class != Machine && strings.HasPrefix(name, "_"):
		return fmt.Sprintf("a %s command is named with a leading _, which marks a command only programs call", r.Class)
	case r.Class == Machine && r.Exempt == "" && OnPath(r.Path) && !strings.HasPrefix(name, "_"+r.Family+"-"):
		return fmt.Sprintf("a MACHINE command on PATH without the _%s- prefix; rename it to _%s-<name> with its callers, or record why it is exempt", r.Family, r.Family)
	default:
		return ""
	}
}
