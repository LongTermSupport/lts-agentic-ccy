package screen

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Excerpt is the only text about a pane that may leave the machine in a raise: the class and,
// when a golden recognises the screen, that golden's own stored header (never the pane's line).
// It is built only by NewExcerpt, so a raise cannot be handed a raw pane. A pane holds whatever a
// person or an agent put there, a typed secret included, and no pattern list can mask all of it,
// so the default carries no free pane text at all (#188).
type Excerpt struct {
	class  Class
	header string
}

// header is a screen a golden names: Sign is what its line starts with once trimmed, Text is the
// stored words that stand for it. Text, not the pane's line, is what is sent.
type header struct{ Sign, Text string }

// knownHeaders is the golden table. A screen recognised only by prefix still sends Text alone, so
// anything after the prefix on the pane's line travels nowhere.
var knownHeaders = []header{
	{"Do you want to proceed?", "Do you want to proceed?"},
	{"↑/↓ to navigate", "selection menu"},
	{"Resume session", "conversation picker"},
	{"Enter to resume · Esc to cancel", "conversation picker"},
}

const (
	// maxColumns is the widest a line of an excerptable pane may be.
	maxColumns = 120
	// maxRun is the longest unbroken run of non-space characters an excerptable pane may hold: a
	// token, a key or a hash is one.
	maxRun = 40
)

// secretShapes are shapes that make a pane fail closed. They are a second line behind the
// default of sending no pane text, not the defence itself.
var secretShapes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(pass(word|wd)?|secret|token|api[_-]?key|credential)s?\s*[:=]`),
	regexp.MustCompile(`\b(sk|gh[pousr]|github_pat|xox[a-z]|AKIA|ASIA)[-_A-Za-z0-9]{8,}`),
	regexp.MustCompile(`-----BEGIN`),
	regexp.MustCompile(`://[^/\s:@]+:[^@\s]+@`),
	regexp.MustCompile(`\b[A-Z][A-Z0-9_]{2,}=\S+`),
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.`),
}

// NewExcerpt is the excerpt of a pane of the given class. It is the class name alone when the
// pane holds a line wider than maxColumns, a run of maxRun or more non-space characters, or any
// secret-shaped text, and otherwise the class name with the stored header of the first golden
// the pane's lines match.
func NewExcerpt(class Class, pane string) Excerpt {
	plain := Plain(pane)
	lns := strings.Split(plain, "\n")
	for _, line := range lns {
		if !excerptable(line) {
			return Excerpt{class: class}
		}
	}
	for _, line := range lns {
		line = strings.TrimSpace(line)
		for _, h := range knownHeaders {
			if strings.HasPrefix(line, h.Sign) {
				return Excerpt{class: class, header: h.Text}
			}
		}
	}
	return Excerpt{class: class}
}

func excerptable(line string) bool {
	if utf8.RuneCountInString(line) > maxColumns || longestRun(line) >= maxRun {
		return false
	}
	for _, re := range secretShapes {
		if re.MatchString(line) {
			return false
		}
	}
	return true
}

// longestRun is the length in characters of the longest run of non-space characters in line.
func longestRun(line string) int {
	longest := 0
	for field := range strings.FieldsSeq(line) {
		longest = max(longest, utf8.RuneCountInString(field))
	}
	return longest
}

// String is the words a raise carries about the screen: "<class>" or "<class>: <header>".
func (e Excerpt) String() string {
	if e.header == "" {
		return string(e.class)
	}
	return string(e.class) + ": " + e.header
}
