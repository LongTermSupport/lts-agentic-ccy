// Package defectreport builds the body of an issue for a defect in ccy or the team tooling from a
// closed set of fields, and refuses a field that looks like an install detail. The repositories
// are public and an issue cannot be retracted, so nothing but the named fields can reach the body
// and a field that matches a class of private detail is refused, never edited: the author rewrites
// it. The package prints and files nothing.
package defectreport

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Report is the closed field set. Exit is optional, as are Expected and Steps.
type Report struct {
	Tool     string
	Version  string
	Summary  string
	Happened string
	Expected string
	Steps    string
	Exit     string
}

const (
	maxSummary = 120
	ccyRepo    = "LongTermSupport/lts-agentic-ccy"
	chatRepo   = "LongTermSupport/lts-agentic-teamchat"
	kitRepo    = "LongTermSupport/lts-agentic-go-kit"
)

// repositories is the one table of which repository owns which tool.
var repositories = map[string]string{
	"ccy":                        ccyRepo,
	"ccy-sessions":               ccyRepo,
	"ccy-teams":                  ccyRepo,
	"claude-yolo":                ccyRepo,
	"ccy-start-claude":           ccyRepo,
	"ccy-network-policy":         ccyRepo,
	"ccy-token-usable":           ccyRepo,
	"ccy-session-token-failover": ccyRepo,
	"ccy-session-usage-snapshot": ccyRepo,
	"ccy-defect-report":          ccyRepo,
	"teamchat":                   chatRepo,
	"teamchat-admin":             chatRepo,
	"go-kit":                     kitRepo,
}

// exitStatus is the shape of the exit-status field.
var exitStatus = regexp.MustCompile(`^\d{1,3}$`)

// Missing is a required field that was empty.
type Missing struct{ Field string }

func (m Missing) Error() string { return "the " + m.Field + " field is required and was empty" }

// Refusal is a field that matches a class of private detail. It names the field and the class,
// never the text, so the refusal itself can be shown or logged.
type Refusal struct{ Field, Class string }

func (r Refusal) Error() string {
	return "the " + r.Field + " field holds " + r.Class + ": rewrite it without that detail and run again"
}

// Repository is the repository that owns tool, or an error listing the tools the table holds.
func Repository(tool string) (string, error) {
	if repo, ok := repositories[strings.ToLower(strings.TrimSpace(tool))]; ok {
		return repo, nil
	}
	known := make([]string, 0, len(repositories))
	for name := range repositories {
		known = append(known, name)
	}
	sort.Strings(known)
	return "", fmt.Errorf("no repository is known for tool %q: the tools are %s", tool, strings.Join(known, ", "))
}

// class is one kind of private detail and the pattern that finds it.
type class struct {
	name    string
	pattern *regexp.Regexp
	// allowed holds matches that are not private after all: the tools' own names.
	allowed map[string]bool
}

// toolNames are the commands whose names a report may use, so the session-name class does not
// refuse them.
func toolNames() map[string]bool {
	names := make(map[string]bool, len(repositories))
	for name := range repositories {
		names[name] = true
	}
	return names
}

// classes are tried in order; the first that matches names the refusal.
var classes = []class{
	{name: "a token or key", pattern: regexp.MustCompile(
		`\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}|\bsk-[A-Za-z0-9_-]{16,}|\bxox[abprs]-[A-Za-z0-9-]{10,}|\bAKIA[0-9A-Z]{16}\b|-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{name: "a team or seat handle", pattern: regexp.MustCompile(`[a-z0-9][a-z0-9-]*\.\d+\+[a-z0-9][a-z0-9.-]*`)},
	{name: "a path in a home or checkout directory", pattern: regexp.MustCompile(
		`/(?:home|root|Users|workspace|srv|mnt|media)/\S+|~/\S+`)},
	{name: "an IP address", pattern: regexp.MustCompile(
		`\b\d{1,3}(?:\.\d{1,3}){3}\b|(?i:\b(?:[0-9a-f]{1,4}:){1,7}:(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6})?|\b(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}\b)`)},
	{name: "an e-mail address", pattern: regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)},
	{name: "an internal host name", pattern: regexp.MustCompile(
		`(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:internal|local|lan|home|corp|lxc|podman|localdomain)\b`)},
	{name: "a session or container name", pattern: regexp.MustCompile(`\bccy-[a-z0-9]+(?:-[a-z0-9]+)*`), allowed: toolNames()},
}

// judge refuses text that matches a class, naming field and class.
func judge(field, text string) error {
	for _, c := range classes {
		for _, hit := range c.pattern.FindAllString(text, -1) {
			if !c.allowed[strings.ToLower(hit)] {
				return Refusal{Field: field, Class: c.name}
			}
		}
	}
	return nil
}

// fields are the free-text fields in the order they are judged and shown.
func fields(r Report) []struct{ name, text string } {
	return []struct{ name, text string }{
		{"version", r.Version},
		{"summary", r.Summary},
		{"happened", r.Happened},
		{"expected", r.Expected},
		{"steps", r.Steps},
	}
}

// check is the whole of a report's validation: required fields, then the classes of private
// detail in every free-text field, then the shape of the two shaped fields.
func check(r Report) error {
	for _, f := range []struct{ name, text string }{
		{"tool", r.Tool}, {"version", r.Version}, {"summary", r.Summary}, {"happened", r.Happened},
	} {
		if strings.TrimSpace(f.text) == "" {
			return Missing{Field: f.name}
		}
	}
	if _, err := Repository(r.Tool); err != nil {
		return err
	}
	for _, f := range fields(r) {
		if err := judge(f.name, f.text); err != nil {
			return err
		}
	}
	if strings.ContainsAny(r.Summary, "\r\n") || utf8.RuneCountInString(r.Summary) > maxSummary {
		return fmt.Errorf("the summary is one line of at most %d characters: it is the issue's title", maxSummary)
	}
	if r.Exit != "" && !exitStatus.MatchString(r.Exit) {
		return fmt.Errorf("the exit status is a number, got %q", r.Exit)
	}
	return nil
}

// Title is the issue's title: the tool, then the summary.
func Title(r Report) (string, error) {
	if err := check(r); err != nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(r.Tool)) + ": " + strings.TrimSpace(r.Summary), nil
}

// Body is the issue's body, built from the named fields and nothing else.
func Body(r Report) (string, error) {
	if err := check(r); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**Tool:** %s %s\n\n", strings.ToLower(strings.TrimSpace(r.Tool)), strings.TrimSpace(r.Version))
	section(&b, "What happened", r.Happened)
	section(&b, "What was expected", r.Expected)
	section(&b, "Steps to reproduce", r.Steps)
	if r.Exit != "" {
		fmt.Fprintf(&b, "exit status: %s\n\n", r.Exit)
	}
	b.WriteString("_Generated by ccy-defect-report from these fields only._\n")
	return b.String(), nil
}

// section writes a heading and its text when the text is not empty.
func section(b *strings.Builder, heading, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	fmt.Fprintf(b, "## %s\n\n%s\n\n", heading, strings.TrimSpace(text))
}
