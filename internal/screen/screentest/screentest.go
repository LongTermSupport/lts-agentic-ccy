// Package screentest holds the panes tests use for a session that is running normally, so a test
// that needs "a session at its prompt" names the screen Claude Code draws and not a word.
package screentest

import "strings"

// rule is the line that frames Claude Code's input box.
var rule = strings.Repeat("─", 60)

// Ready is a pane with the input box drawn and empty: a session waiting for its next prompt.
var Ready = strings.Join([]string{"● the last reply", "", rule, "❯ ", rule, "  ? for shortcuts", ""}, "\n")
