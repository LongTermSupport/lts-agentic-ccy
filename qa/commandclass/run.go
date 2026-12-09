package commandclass

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
)

// The statuses qa-command-class exits with: every install declared and named right, a finding,
// and a run that could not judge.
const (
	ExitOK        = 0
	ExitFailed    = 1
	ExitCannotRun = 2
)

// Gate runs every check over the tree at fsys: the installs the Dockerfile makes, the commands
// the npm table declares for its global npm installs, and the runtime columns. It returns the
// verdict and every install it judged. The npm table may be absent only while the Dockerfile
// installs no npm package (each one is a finding without it).
func Gate(fsys fs.FS, rows []Row) (Result, []Install, error) {
	installs, err := Discover(fsys)
	if err != nil {
		return Result{}, nil, err
	}
	pkgs, err := DiscoverNpm(fsys)
	if err != nil {
		return Result{}, nil, err
	}
	lines, err := readNpmTable(fsys)
	if err != nil {
		return Result{}, nil, err
	}
	npmInstalls, findings := CheckNpm(lines, pkgs)
	installs = mergeInstalls(installs, npmInstalls)
	res := Check(rows, installs)
	runtime, err := CheckRuntime(fsys, rows)
	if err != nil {
		return Result{}, nil, err
	}
	res.Findings = append(append(findings, res.Findings...), runtime...)
	return res, installs, nil
}

func readNpmTable(fsys fs.FS) ([]NpmLine, error) {
	body, err := fs.ReadFile(fsys, NpmTablePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseNpm(string(body))
}

// mergeInstalls adds the installs of more not already in installs, by path, sorted.
func mergeInstalls(installs, more []Install) []Install {
	seen := make(map[string]bool, len(installs))
	for _, in := range installs {
		seen[in.Path] = true
	}
	for _, in := range more {
		if !seen[in.Path] {
			seen[in.Path] = true
			installs = append(installs, in)
		}
	}
	slices.SortFunc(installs, func(a, b Install) int { return strings.Compare(a.Path, b.Path) })
	return installs
}

// Run judges the repository at fsys, reports on out and errOut, and returns the exit status.
func Run(fsys fs.FS, out, errOut io.Writer) int {
	body, err := fs.ReadFile(fsys, TablePath)
	if err != nil {
		fmt.Fprintf(errOut, "✗ command-class: cannot read %s: %v\n", TablePath, err)
		return ExitCannotRun
	}
	rows, err := Parse(string(body))
	if err != nil {
		fmt.Fprintf(errOut, "✗ command-class: %v\n", err)
		return ExitCannotRun
	}
	res, installs, err := Gate(fsys, rows)
	if err != nil {
		fmt.Fprintf(errOut, "✗ command-class: cannot read the installs: %v\n", err)
		return ExitCannotRun
	}
	coverage := fmt.Sprintf("COVERAGE: %d of %d rows matched to an install found (%d linked at run time, each checked against its linker); "+
		"RUN lines are read for COPY, install, redirect, link and tar into a PATH directory; "+
		"npm -g packages are read with the commands %s declares; pip and pipx installs are not read",
		res.Matched, res.Discoverable, len(rows)-res.Discoverable, NpmTablePath)
	if len(res.Findings) > 0 {
		for _, f := range res.Findings {
			fmt.Fprintf(errOut, "✗ %s\n", f)
		}
		fmt.Fprintln(errOut, coverage)
		fmt.Fprintf(errOut, "✗ command-class: %d finding(s) over %d install(s) and %d row(s)\n", len(res.Findings), len(installs), len(rows))
		return ExitFailed
	}
	fmt.Fprintln(out, coverage)
	fmt.Fprintf(out, "COMMAND-CLASS-OK: %d install(s) onto PATH, each declared in %s and named for its class\n", len(installs), TablePath)
	return ExitOK
}
