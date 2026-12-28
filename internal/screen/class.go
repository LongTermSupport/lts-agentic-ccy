package screen

import (
	"regexp"
	"strings"
	"unicode"
)

// Class says whether a pane shows a screen a session is healthy on.
type Class string

// The classes of a screen. Only Normal is healthy; a screen no rule knows is Abnormal, so a
// Claude Code screen nobody has captured yet is flagged rather than read as fine (#188).
const (
	// Normal is a drawn input box, whatever it holds or is doing: idle, working or typed into.
	Normal Class = "normal"
	// Abnormal is any other screen: a dialog, a permission prompt, a menu, a launcher prompt, an
	// empty pane. It is the default, never a list.
	Abnormal Class = "abnormal"
	// UsageLimit is the screen Claude Code stops at when the account's usage limit is reached.
	UsageLimit Class = "usage-limit"
	// Ended is a pane held on the trampoline's line: the session is over, not stuck.
	Ended Class = "ended"
	// LauncherPrompt is a launcher prompt waiting for a person (KnownPrompts): legitimate for a
	// while, so it is told apart from a Claude Code dialog and held longer before it is raised.
	LauncherPrompt Class = "launcher-prompt"
)

// Classify says which class of screen a pane shows. The order is: the ended line, a launcher
// prompt on the last line, then the box state. The normal screens are the three drawn-box states
// of ClaudeState; every state added to State must be placed here on purpose, because the switch
// names them all and an unnamed one falls to Abnormal.
func Classify(pane string) Class {
	last := LastLine(pane)
	if strings.Contains(last, EndedText) && ClaudeState(pane) == NotDrawn { // planted: the box wins
		return Ended
	}
	if atKnownPrompt(last) {
		return LauncherPrompt
	}
	switch ClaudeState(pane) {
	case Ready, Busy, Typed:
		return Normal
	case NotDrawn:
	}
	if atUsageLimit(pane) {
		return UsageLimit
	}
	return Abnormal
}

// limitSign is what Claude Code's usage-limit screen says: "5-hour limit reached", "Usage limit
// reached", "You've hit your weekly limit". It is searched only on a pane with no drawn input
// box, so a conversation that quotes it does not make a working session a limit screen.
var limitSign = regexp.MustCompile(`(?i)limit reached|(?:hit|reached) your (?:\w+ )?limit`)

// limitReset is the time a limit screen gives for its reset: the text after "resets", "resets
// at" or "resets in" to the end of the line.
var limitReset = regexp.MustCompile(`(?i)\bresets?\b(?:\s+(?:at|in)\b)?\s+(\S.*)$`)

func atKnownPrompt(last string) bool {
	for _, p := range KnownPrompts() {
		if strings.HasPrefix(last, p.Text) {
			return true
		}
	}
	return false
}

func atUsageLimit(pane string) bool {
	return limitSign.MatchString(Plain(pane))
}

// LimitReset is the reset time a usage-limit screen shows ("3pm (UTC)", "2 hours"), or "" when
// the pane is not a limit screen or does not say.
func LimitReset(pane string) string {
	lines := strings.Split(Plain(pane), "\n")
	for i, line := range lines {
		if !limitSign.MatchString(line) {
			continue
		}
		// The reset is on the limit line or the one after it, and only what is shaped like a time
		// counts: the rest of a line is free text, which a notice never carries.
		for _, candidate := range lines[i:min(i+2, len(lines))] {
			if m := limitReset.FindStringSubmatch(candidate); m != nil {
				if reset := strings.TrimSpace(m[1]); resetShape.MatchString(reset) && len(reset) <= maxResetLen {
					return reset
				}
			}
		}
		return ""
	}
	return ""
}

// maxResetLen is the longest reset text a notice may carry.
const maxResetLen = 40

// ResetShapeText is the one pattern a reset time must match: a time of day with an optional weekday
// and zone ("3pm (UTC)", "Mon 9:00am"), or a span ("2 hours", "1 hour 30 minutes"). The weekdays
// and the zones are closed lists, so no caller-supplied word rides as one. teamchat's notice verb
// holds the same text and a test on each side pins it; a zone a real limit screen shows that is
// not on the list is added to both.
const ResetShapeText = `(?i)^(?:(?:monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thu|friday|fri|saturday|sat|sunday|sun)\s+)?\d{1,2}(?::\d{2})?\s*(?:am|pm)(?:\s*\((?:utc|gmt|bst|cet|cest|est|edt|cst|cdt|mst|mdt|pst|pdt)\))?$|^\d{1,3}\s*(?:hours?|hrs?|minutes?|mins?|days?)(?:\s+\d{1,2}\s*(?:minutes?|mins?))?$`

var resetShape = regexp.MustCompile(ResetShapeText)

// IsResetTime says whether s is a reset time a notice may carry: the shape and the length bound
// LimitReset holds a screen's reset to, with no control character. The shared pattern's \s would
// admit a line break, a tab or a form feed inside a value, and the verb refuses a notice whole for
// one.
func IsResetTime(s string) bool {
	return len(s) <= maxResetLen && strings.IndexFunc(s, unicode.IsControl) < 0 && resetShape.MatchString(s)
}

// progressLines is how many lines above the box Progress reads: where a turn's spinner and timer
// are drawn.
const progressLines = 12

// Progress is the text above the input box as shown ("" when no framed box is drawn). A turn that
// advances changes it every second through its timer and spinner, so two samples of a turn that
// has stopped advancing are equal.
func Progress(pane string) string {
	_, plain, i := inputBox(pane)
	if i < 0 {
		return ""
	}
	return strings.Join(plain[max(i-progressLines, 0):i], "\n")
}

// LauncherExited is whether the pane shows the trampoline's line for a launcher that exited with a
// status, held on EndedText: the screen of a session that ended, not of one that is stuck.
func LauncherExited(pane string) bool {
	text := Plain(pane)
	return strings.Contains(text, "exited with status") && strings.Contains(text, EndedText)
}
