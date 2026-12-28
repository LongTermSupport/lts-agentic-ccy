package doclinks

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// link is one link target written in a document, and the line it is on.
type link struct {
	line   int
	target string
}

// document is what the gate reads out of one markdown file. unclosed is the line of a code fence
// that nothing closes, or 0.
type document struct {
	links    []link
	anchors  map[string]bool
	unclosed int
}

const (
	// fenceMarks is the shortest run of ` or ~ that opens a code fence.
	fenceMarks = 3
	// codeIndent is the indent that makes a line a code block, not a paragraph.
	codeIndent = "    "
)

var (
	// inlineLink matches the target of [text](target) and ![alt](target): a target in angle
	// brackets, or one with no space and at most one level of brackets, then an optional title.
	inlineLink = regexp.MustCompile(`\]\(\s*(<[^<>]*>|(?:[^()\s]|\([^()\s]*\))+)` +
		`(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)
	// referenceLink matches a reference definition, [id]: target.
	referenceLink = regexp.MustCompile(`^ {0,3}\[[^\]^]+\]:\s+(<[^<>]*>|\S+)`)
	atxHeading    = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	setextRule    = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
	codeSpan      = regexp.MustCompile("``[^`]*(?:`[^`]+)*``|`[^`]*`")
	htmlComment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlTag       = regexp.MustCompile(`</?[A-Za-z][^<>]*>`)
	linkText      = regexp.MustCompile(`!?\[([^\]]*)\](?:\([^)]*\)|\[[^\]]*\])`)
	underscored   = regexp.MustCompile(`(^|[^\p{L}\p{N}_])_+([^_]+?)_+($|[^\p{L}\p{N}_])`)
	quoteMarker   = regexp.MustCompile(`^ {0,3}> ?`)
	listMarker    = regexp.MustCompile(`^ {0,3}(?:[-*+]|[0-9]{1,9}[.)])[ \t]+`)
	// htmlID matches the id of any tag and the name of an <a>: GitHub links to both.
	htmlID = regexp.MustCompile(`<(?:a\s(?:[^<>]*?\s)?name|[A-Za-z][^<>]*?\sid)` +
		`\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// blocks follows the code blocks of a document from one line to the next.
type blocks struct {
	fence      string
	fenceLine  int
	fenceDepth int // the quote markers around the open fence
	inList     bool
	blank      bool // the last line was blank
	indented   bool // the last line that was not blank was in an indented code block
}

// code reports whether line is part of a code block.
func (b *blocks) code(line string, number int) bool {
	if b.fence != "" {
		inner, depth := unquote(line, b.fenceDepth)
		if depth == b.fenceDepth {
			if closesFence(inner, b.fence) {
				b.fence = ""
			}
			return true
		}
		b.fence = "" // the quote ended, and the fence with it
	}
	inner, depth := unquote(line, len(line))
	if b.indentedCode(inner) {
		return true
	}
	mark := opensFence(inner)
	if mark != "" {
		b.fence, b.fenceLine, b.fenceDepth = mark, number, depth
	}
	return mark != ""
}

// indentedCode reports whether line, without its quote markers, is in an indented code block.
// Inside a list an indented line is taken for the item's text, so that no link a reader sees goes
// unjudged.
func (b *blocks) indentedCode(line string) bool {
	if strings.TrimSpace(line) == "" {
		b.blank = true
		return false
	}
	deep := strings.HasPrefix(line, codeIndent) || strings.HasPrefix(line, "\t")
	switch {
	case deep && !b.inList && (b.blank || b.indented):
		b.blank, b.indented = false, true
		return true
	case listMarker.MatchString(line):
		b.inList = true
	case b.blank && line == strings.TrimLeft(line, " \t"):
		b.inList = false
	}
	b.blank, b.indented = false, false
	return false
}

// unquote takes up to limit block quote markers off line, and says how many it took.
func unquote(line string, limit int) (string, int) {
	depth := 0
	for depth < limit {
		marker := quoteMarker.FindString(line)
		if marker == "" {
			break
		}
		line, depth = line[len(marker):], depth+1
	}
	return line, depth
}

// headingText is the text of the ATX heading on line, inside a quote or a list item too.
func headingText(line string) (string, bool) {
	inner, _ := unquote(line, len(line))
	m := atxHeading.FindStringSubmatch(listMarker.ReplaceAllString(inner, ""))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// parse reads the links and heading anchors of a markdown text. Nothing inside a code block, an
// HTML comment or (for links and HTML ids) a code span is a link, a heading or an anchor.
func parse(text string) document {
	doc := document{anchors: map[string]bool{}}
	seen := map[string]int{}
	code := blocks{blank: true}
	var above paragraph
	// A comment is blanked, keeping its newlines, so that line numbers stay true.
	text = htmlComment.ReplaceAllStringFunc(text, func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	})
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if code.code(line, n+1) {
			above = paragraph{}
			continue
		}
		doc.links = append(doc.links, linksOf(line, n+1)...)
		for _, m := range htmlID.FindAllStringSubmatch(codeSpan.ReplaceAllString(line, "code"), -1) {
			doc.anchors[m[1]+m[2]] = true
		}
		heading, ok := headingText(line)
		if !ok {
			heading, ok = above.underlinedBy(line)
		}
		if ok {
			addAnchor(doc.anchors, seen, heading)
			// An indented line right after a heading is code.
			above, code.blank = paragraph{}, true
			continue
		}
		above = paragraphOn(line)
	}
	// A fence in a quote ends with the quote, so only an unquoted one can be left open.
	if code.fence != "" && code.fenceDepth == 0 {
		doc.unclosed = code.fenceLine
	}
	return doc
}

// paragraph is a line that a setext rule under it would make a heading, with the quote and list
// item it is in: depth is the quote markers, indent the columns of a list marker.
type paragraph struct {
	text          string
	depth, indent int
}

// paragraphOn is the paragraph on line, with an empty text when there is none.
func paragraphOn(line string) paragraph {
	inner, depth := unquote(line, len(line))
	indent := len(listMarker.FindString(inner))
	return paragraph{text: plainParagraphLine(inner[indent:]), depth: depth, indent: indent}
}

// underlinedBy is the heading text when line is a setext rule under p, in the same quote and
// list item.
func (p paragraph) underlinedBy(line string) (string, bool) {
	inner, depth := unquote(line, len(line))
	rule, inside := strings.CutPrefix(inner, strings.Repeat(" ", p.indent))
	if p.text == "" || depth != p.depth || !inside || !setextRule.MatchString(rule) {
		return "", false
	}
	return p.text, true
}

// plainParagraphLine is line when a setext rule under it would make it a heading, else "".
func plainParagraphLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(line, codeIndent) ||
		strings.ContainsRune("-*+>|#", rune(trimmed[0])) {
		return ""
	}
	return trimmed
}

// opensFence is the run of marks that opens a code fence on line, or "".
func opensFence(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return ""
	}
	run := len(trimmed) - len(strings.TrimLeft(trimmed, trimmed[:1]))
	// A ` fence's info string holds no `: such a line is a code span.
	if run < fenceMarks || (trimmed[0] == '`' && strings.Contains(trimmed[run:], "`")) {
		return ""
	}
	return trimmed[:run]
}

// closesFence reports whether line closes the fence opened by mark.
func closesFence(line, mark string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, mark) && strings.Trim(trimmed, mark[:1]) == ""
}

func linksOf(line string, number int) []link {
	bare := codeSpan.ReplaceAllString(line, "code")
	var links []link
	for _, m := range inlineLink.FindAllStringSubmatch(bare, -1) {
		links = append(links, link{line: number, target: strings.Trim(m[1], "<>")})
	}
	if m := referenceLink.FindStringSubmatch(bare); m != nil {
		links = append(links, link{line: number, target: strings.Trim(m[1], "<>")})
	}
	return links
}

// addAnchor records the anchor GitHub gives heading: its slug, with -1, -2 and so on for a slug
// already taken.
func addAnchor(anchors map[string]bool, seen map[string]int, heading string) {
	base := slug(heading)
	name := base
	for anchors[name] {
		seen[base]++
		name = base + "-" + strconv.Itoa(seen[base])
	}
	anchors[name] = true
}

// slug is GitHub's: the rendered text in lower case, without anything but letters, marks,
// numbers, spaces, hyphens and underscores, each space then a hyphen.
func slug(heading string) string {
	var text strings.Builder
	last := 0
	for _, at := range codeSpan.FindAllStringIndex(heading, -1) {
		text.WriteString(rendered(heading[last:at[0]]))
		text.WriteString(strings.Trim(heading[at[0]:at[1]], "`"))
		last = at[1]
	}
	text.WriteString(rendered(heading[last:]))

	var out strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text.String())) {
		switch {
		case r == ' ':
			out.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r):
			out.WriteRune(r)
		}
	}
	return out.String()
}

// rendered is heading text outside code spans as a reader sees it: a link is its text, a tag is
// nothing, and underscores used for emphasis are gone.
func rendered(s string) string {
	s = linkText.ReplaceAllString(s, "$1")
	s = htmlTag.ReplaceAllString(s, "")
	return underscored.ReplaceAllString(s, "$1$2$3")
}
