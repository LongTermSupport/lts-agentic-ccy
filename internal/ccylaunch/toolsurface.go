package ccylaunch

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The declared tool surface of a CI job class (Plan 00009). This table is the one source: the
// --disallowedTools flag string, the startup assertions and the documentation all read it.
//
// It is not a security boundary: Bash can write, so only the scope of the token a job is given
// stops a push. Removing Edit and Write narrows what the agent reaches for, nothing more.
//
// The flag composes with --dangerously-skip-permissions: it removes the tool from the session
// (measured against the CLI), so nothing waits on a prompt. MCP is never named here: a
// denylist entry for an mcp__ tool fails open on a typo, so a server is allowed or not as a
// whole, by --mcp-config with --strict-mcp-config.
type surface struct {
	Class  string
	Job    string   // the events the class is for, as documentation
	Denied []string // tool names withdrawn from the session
}

const (
	disallowedFlag = "--disallowedTools"
	mcpPrefix      = "mcp__"
)

var surfaces = []surface{
	{Class: "A", Job: "push and pull_request: runs the suite, reads, never writes the tree itself", Denied: []string{"Edit", "Write", "NotebookEdit"}},
	{Class: "B", Job: "issues and issue_comment: reads only, no shell", Denied: []string{"Bash", "Edit", "Write", "NotebookEdit"}},
}

func classNames() string {
	names := make([]string, 0, len(surfaces))
	for _, s := range surfaces {
		names = append(names, s.Class)
	}

	return strings.Join(names, ", ")
}

// surfaceOf is the class's surface, or an error naming the classes there are.
func surfaceOf(class string) (surface, error) {
	for _, s := range surfaces {
		if s.Class == class {
			return s, nil
		}
	}

	return surface{}, fmt.Errorf("%q is not a job class; the classes are %s", class, classNames())
}

// Flag is the claude arguments that impose the surface.
func (s surface) Flag() []string {
	return []string{disallowedFlag, strings.Join(s.Denied, ",")}
}

func (s surface) deniesBash() bool { return slices.Contains(s.Denied, "Bash") }

// assertFlagExists is assertion 1: the claude the image holds still has the flag. The CLI
// updates daily, and a flag it dropped would leave the job with every tool and no error.
func assertFlagExists(claudeHelp string) error {
	if !strings.Contains(claudeHelp, disallowedFlag) {
		return fmt.Errorf("the image's claude --help has no %s: the tool surface cannot be imposed", disallowedFlag)
	}

	return nil
}

// assertTable is assertion 4: the declared table is coherent: no MCP tool is named in a
// denylist, and class A (which runs the suite) never denies Bash.
func assertTable(s surface) error {
	var problems []error

	for _, name := range s.Denied {
		if strings.HasPrefix(name, mcpPrefix) {
			problems = append(problems, fmt.Errorf("class %s denies %s: an MCP tool is never named in a denylist", s.Class, name))
		}
	}

	if s.Class == "A" && s.deniesBash() {
		problems = append(problems, fmt.Errorf("class A denies Bash: its job is to run the suite"))
	}

	return errors.Join(problems...)
}

// AssertObserved is assertions 2 and 3: the tools a session reports are exactly the declared
// set (a diff both ways, so a renamed or newly added write tool fails the job until someone
// declares it), and for class A Bash is among them (a class-A job that lost Bash would skip the
// suite and pass).
func (s surface) AssertObserved(observed, declared []string) error {
	var problems []error

	for _, name := range observed {
		if !slices.Contains(declared, name) {
			problems = append(problems, fmt.Errorf("the session has the tool %s, which class %s does not declare", name, s.Class))
		}
	}

	for _, name := range declared {
		if !slices.Contains(observed, name) {
			problems = append(problems, fmt.Errorf("the session lacks the tool %s, which class %s declares", name, s.Class))
		}
	}

	if !s.deniesBash() && !slices.Contains(observed, "Bash") {
		problems = append(problems, fmt.Errorf("class %s needs Bash and the session has none", s.Class))
	}

	return errors.Join(problems...)
}

// parseToolNames reads a declared or captured tool list: one name per line, blank lines and
// lines led by # ignored.
func parseToolNames(text string) []string {
	var names []string

	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		names = append(names, line)
	}

	return names
}
