package ccylaunch

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// usageNamesOption makes --token-usage list what the API's answer holds, by name only: each
// response header's name and each top-level body key, never a value. It settles which fields the
// answer offers without a value of a real token ever being printed.
const usageNamesOption = "--names"

// headerName is a response header's name as the API sends it: letters, digits and hyphens.
var headerName = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// fieldName is a body key worth showing: a plain name, not data.
var fieldName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// usageShapeOption adds, to --names, the class of each value: a flag, a whole number, a fraction,
// a word, an empty value, an object or a list, anything else being "other". The class says how to
// read a field and cannot identify an account, which a value could.
const usageShapeOption = "--shape"

var (
	wholeNumber = regexp.MustCompile(`^[0-9]+$`)
	fraction    = regexp.MustCompile(`^[0-9]*\.[0-9]+$`)
	plainWord   = regexp.MustCompile(`^[A-Za-z_-]+$`)
)

// shapeOf is the class of one value, as printed: never the value.
func shapeOf(value string) string {
	switch {
	case value == "":
		return "empty"
	case value == "true" || value == "false":
		return "flag"
	case wholeNumber.MatchString(value):
		return "whole number"
	case fraction.MatchString(value):
		return "fraction"
	case plainWord.MatchString(value):
		return "word"
	}
	return "other"
}

// jsonShapeOf is the class of one JSON value: an object, a list, or the class of its text.
func jsonShapeOf(raw json.RawMessage) string {
	text := strings.TrimSpace(string(raw))
	switch {
	case strings.HasPrefix(text, "{"):
		return "object"
	case strings.HasPrefix(text, "["):
		return "list"
	case text == "null":
		return "empty"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return shapeOf(s)
	}
	return shapeOf(text)
}

// seenNames are the names one token's answer held, the class of each value, and what could not
// be read of it.
type seenNames struct {
	headers, bodyKeys []string
	headerShape       map[string]string
	bodyShape         map[string]string
	bodyHidden        int
	bodyNote          string
}

// namesLog keeps what each fetch saw; the fetches run together, so it holds its own lock.
type namesLog struct {
	mu   sync.Mutex
	seen map[string]seenNames
}

func (l *namesLog) put(name string, s seenNames) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]seenNames{}
	}
	l.seen[name] = s
}

// noteNames keeps the names in a token's answer: the dumped headers and the body file.
func (r *usageReport) noteNames(name string, rawHeaders []byte, bodyPath string) {
	seen := seenNames{headers: headerNames(rawHeaders), headerShape: headerShapes(rawHeaders)}
	body, err := rootfs.ReadFile(bodyPath)
	switch {
	case err != nil:
		seen.bodyNote = "body could not be read"
	default:
		keys, shapes, hidden, isObject := bodyKeys(body)
		if isObject {
			seen.bodyKeys, seen.bodyShape, seen.bodyHidden = keys, shapes, hidden
		} else {
			seen.bodyNote = "body is not a JSON object"
		}
	}
	r.log.put(name, seen)
}

// headerNames is the sorted, lower-cased names in dumped headers, once each. The status line and
// anything not shaped like a header name is left out.
func headerNames(raw []byte) []string {
	var names []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		name, _, found := strings.Cut(strings.TrimSuffix(line, "\r"), ":")
		if found && headerName.MatchString(name) {
			names = append(names, strings.ToLower(name))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// headerShapes is the class of each header's value, by lower-cased name; the first line of a name
// counts.
func headerShapes(raw []byte) map[string]string {
	shapes := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		name, value, found := strings.Cut(strings.TrimSuffix(line, "\r"), ":")
		if !found || !headerName.MatchString(name) {
			continue
		}
		name = strings.ToLower(name)
		if _, seen := shapes[name]; !seen {
			shapes[name] = shapeOf(strings.TrimSpace(value))
		}
	}
	return shapes
}

// bodyKeys is the sorted top-level keys of a JSON object that are plain field names, the class of
// each one's value, how many keys were not plain, and false when the body is not an object. A key
// that is data (an address, an identifier, anything long or odd) may identify an account, so it is
// counted and never shown.
func bodyKeys(body []byte) ([]string, map[string]string, int, bool) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil || object == nil {
		return nil, nil, 0, false
	}
	var keys []string
	shapes := map[string]string{}
	hidden := 0
	for key, value := range object {
		if fieldName.MatchString(key) {
			keys = append(keys, key)
			shapes[key] = jsonShapeOf(value)
		} else {
			hidden++
		}
	}
	slices.Sort(keys)
	return keys, shapes, hidden, true
}

// shapeSuffix is the class of a value after its name when --shape was asked, else nothing.
func (r *usageReport) shapeSuffix(class string) string {
	if !r.shape {
		return ""
	}
	return " " + class
}

// printNames is the diagnostic: for each token read, its name and the names its answer held.
func (r *usageReport) printNames() term.ExitCode {
	var b strings.Builder
	for _, n := range r.names {
		if !n.valid {
			continue
		}
		fmt.Fprintf(&b, "%s\n", n.name)
		seen, read := r.log.seen[n.name]
		if !read {
			b.WriteString("  nothing was read for it\n")
			continue
		}
		for _, h := range seen.headers {
			fmt.Fprintf(&b, "  header %s%s\n", h, r.shapeSuffix(seen.headerShape[h]))
		}
		for _, k := range seen.bodyKeys {
			fmt.Fprintf(&b, "  body-key %s%s\n", k, r.shapeSuffix(seen.bodyShape[k]))
		}
		switch {
		case seen.bodyHidden == 1:
			b.WriteString("  1 body key is not a plain field name and is not shown\n")
		case seen.bodyHidden > 1:
			fmt.Fprintf(&b, "  %d body keys are not plain field names and are not shown\n", seen.bodyHidden)
		}
		if seen.bodyNote != "" {
			fmt.Fprintf(&b, "  %s\n", seen.bodyNote)
		}
	}
	var p term.Printer
	p.Print(r.f.Stdout, b.String())
	if p.Err() != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}
