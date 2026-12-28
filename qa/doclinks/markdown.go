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

// document is what the gate reads out of one markdown file.
type document struct {
	links   []link
	anchors map[string]bool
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
)

// parse reads the links and heading anchors of a markdown text. Nothing inside a code fence, an
// HTML comment or (for links) a code span is a link or a heading.
func parse(text string) document {
	doc := document{anchors: map[string]bool{}}
	seen := map[string]int{}
	fence := ""
	paragraph := ""
	// A comment is blanked, keeping its newlines, so that line numbers stay true.
	text = htmlComment.ReplaceAllStringFunc(text, func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	})
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if fence != "" {
			if closesFence(line, fence) {
				fence = ""
			}
			continue
		}
		if mark := opensFence(line); mark != "" {
			fence, paragraph = mark, ""
			continue
		}
		doc.links = append(doc.links, linksOf(line, n+1)...)
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			addAnchor(doc.anchors, seen, m[1])
			paragraph = ""
			continue
		}
		if paragraph != "" && setextRule.MatchString(line) {
			addAnchor(doc.anchors, seen, paragraph)
			paragraph = ""
			continue
		}
		paragraph = plainParagraphLine(line)
	}
	return doc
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
