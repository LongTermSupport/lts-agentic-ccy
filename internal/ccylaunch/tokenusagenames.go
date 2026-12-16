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

// seenNames are the names one token's answer held, and what could not be read of it.
type seenNames struct {
	headers, bodyKeys []string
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
	seen := seenNames{headers: headerNames(rawHeaders)}
	body, err := rootfs.ReadFile(bodyPath)
	switch {
	case err != nil:
		seen.bodyNote = "body could not be read"
	default:
		keys, hidden, isObject := bodyKeys(body)
		if isObject {
			seen.bodyKeys, seen.bodyHidden = keys, hidden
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

// bodyKeys is the sorted top-level keys of a JSON object that are plain field names, how many
// others there were, and false when the body is not an object. A key that is data (an address, an
// identifier, anything long or odd) may identify an account, so it is counted and never shown.
func bodyKeys(body []byte) ([]string, int, bool) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil || object == nil {
		return nil, 0, false
	}
	var keys []string
	hidden := 0
	for key := range object {
		if fieldName.MatchString(key) {
			keys = append(keys, key)
		} else {
			hidden++
		}
	}
	slices.Sort(keys)
	return keys, hidden, true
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
			fmt.Fprintf(&b, "  header %s\n", h)
		}
		for _, k := range seen.bodyKeys {
			fmt.Fprintf(&b, "  body-key %s\n", k)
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
