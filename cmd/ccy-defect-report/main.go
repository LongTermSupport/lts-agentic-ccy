// Command ccy-defect-report builds the body of an issue for a defect in ccy or the team tooling
// from a closed set of fields, for a session that met the defect while working on something
// else. It prints and files nothing else: the repositories are public and an issue cannot be
// retracted, so a field that looks like an install detail is refused and the session files with
// gh, after showing the body, only if it passes. See internal/defectreport.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/defectreport"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// exitRefused is the exit status of a report a field of which was refused or is malformed.
const exitRefused term.ExitCode = 65

const usage = `usage: ccy-defect-report [--title | --repository] --tool NAME --version V --summary TEXT --happened TEXT
                         [--expected TEXT] [--steps TEXT] [--exit N]

Builds the body of an issue for a defect in ccy or the team tooling from these fields only and
prints it. --title prints the issue's title instead; --repository --tool NAME prints the
repository that owns the tool, for gh issue create -R. Nothing is filed.

A field that looks like a path in a home or checkout directory, an IP address, an e-mail
address, an internal host name, a team or seat handle, a session or container name, or a token or
key is refused (exit 65) naming the field and the kind, never the text: rewrite it without the
detail. A repeated flag keeps its last value.

  --tool NAME      the tool: ccy, ccy-sessions, ccy-teams, claude-yolo, teamchat, teamchat-admin, go-kit
  --version V      the version the tool prints
  --summary TEXT   one line of at most 120 characters: the title
  --happened TEXT  what happened
  --expected TEXT  what was expected
  --steps TEXT     how to reproduce it
  --exit N         the exit status, a number
`

// valueFlags maps each flag that takes a value to the field it sets.
var valueFlags = map[string]func(*defectreport.Report, string){
	"--tool":     func(r *defectreport.Report, v string) { r.Tool = v },
	"--version":  func(r *defectreport.Report, v string) { r.Version = v },
	"--summary":  func(r *defectreport.Report, v string) { r.Summary = v },
	"--happened": func(r *defectreport.Report, v string) { r.Happened = v },
	"--expected": func(r *defectreport.Report, v string) { r.Expected = v },
	"--steps":    func(r *defectreport.Report, v string) { r.Steps = v },
	"--exit":     func(r *defectreport.Report, v string) { r.Exit = v },
}

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

// parsed is a command line: the report its flags build and what to print of it.
type parsed struct {
	report     defectreport.Report
	title      bool
	repository bool
}

// parse reads the flags; an unknown flag or a flag with no value is its error.
func parse(args []string) (parsed, error) {
	var got parsed
	for i := 0; i < len(args); i++ {
		switch flag := args[i]; flag {
		case "--title":
			got.title = true
		case "--repository":
			got.repository = true
		default:
			set, known := valueFlags[flag]
			if !known {
				return got, fmt.Errorf("unknown option %q", flag)
			}
			if i+1 >= len(args) {
				return got, fmt.Errorf("%s needs a value", flag)
			}
			i++
			set(&got.report, args[i])
		}
	}
	if got.repository && got.report.Tool == "" {
		return got, errors.New("--repository needs --tool")
	}
	return got, nil
}

// put writes s, and says whether it could: a report that cannot be written is a failure, never a
// silent success.
func put(w io.Writer, s string) bool {
	_, err := io.WriteString(w, s)
	return err == nil
}

func run(args []string, stdout, stderr io.Writer) term.ExitCode {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if !put(stdout, usage) {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	got, err := parse(args)
	if err == nil && len(args) == 0 {
		err = errors.New("no fields given")
	}
	if err != nil {
		put(stderr, "ccy-defect-report: "+err.Error()+"\n"+usage)
		return term.ExitUsage
	}
	out, err := render(got)
	if err != nil {
		put(stderr, "ccy-defect-report: "+err.Error()+"\n")
		return exitRefused
	}
	if !put(stdout, out) {
		return term.ExitFailure
	}
	return term.ExitOK
}

// render is what the command line asked to print: the repository, the title or the body.
func render(got parsed) (string, error) {
	switch {
	case got.repository:
		repo, err := defectreport.Repository(got.report.Tool)
		return strings.TrimSpace(repo) + "\n", err
	case got.title:
		title, err := defectreport.Title(got.report)
		return title + "\n", err
	}
	return defectreport.Body(got.report)
}
