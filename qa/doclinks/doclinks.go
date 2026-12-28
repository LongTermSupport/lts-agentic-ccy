// Package doclinks is the rule that a link inside the repository leads somewhere. In every
// tracked markdown file a relative link names a tracked file or directory, and a #anchor names a
// heading of the markdown file it points into, by GitHub's slug rules. A link with a URL scheme
// is not judged: the gate uses no network. An anchor into a file that is not markdown (a line
// anchor) is not judged either, nor is an HTML href or src attribute. A skip exempts the links
// written in a file under it, never a link that points into it.
package doclinks

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The statuses qa-doc-links exits with: every judged link leads somewhere, a finding, and a run
// that could not judge.
const (
	ExitOK        = 0
	ExitFailed    = 1
	ExitCannotRun = 2
)

const markdownExt = ".md"

var scheme = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z0-9+.-]*:|//)`)

// anyDepth separates the two parts of a skip that names a directory at any depth under another.
const anyDepth = "**/"

// Skip is one exemption: the files under Prefix are not judged, for Reason. A Prefix of
// "top/**/name/" covers only the files below a directory called name, at any depth under top.
type Skip struct {
	Prefix string
	Reason string
}

// covers reports whether the skip exempts the file at p.
func (s Skip) covers(p string) bool {
	top, name, deep := strings.Cut(s.Prefix, anyDepth)
	if !deep {
		return strings.HasPrefix(p, s.Prefix)
	}
	below, under := strings.CutPrefix(p, top)
	return under && strings.Contains("/"+below, "/"+name)
}

// ParseSkip reads "directory/=reason".
func ParseSkip(arg string) (Skip, error) {
	prefix, reason, found := strings.Cut(arg, "=")
	if !found || !strings.HasSuffix(prefix, "/") || strings.TrimSpace(reason) == "" {
		return Skip{}, fmt.Errorf("skip %q is not \"directory/=reason\"", arg)
	}
	return Skip{Prefix: prefix, Reason: reason}, nil
}

// Result is what a run judged and found. Skipped counts the files each skip exempted, in the
// order of the skips.
type Result struct {
	Files    int
	Links    int
	Skipped  []int
	Findings []string
}

type judge struct {
	fsys    fs.FS
	tracked map[string]bool
	dirs    map[string]bool
	docs    map[string]document
}

// Judge checks the links of every markdown file in tracked (slash paths from the root of fsys).
func Judge(fsys fs.FS, tracked []string, skips []Skip) (Result, error) {
	j := judge{
		fsys:    fsys,
		tracked: map[string]bool{},
		dirs:    map[string]bool{".": true},
		docs:    map[string]document{},
	}
	for _, p := range tracked {
		j.tracked[p] = true
		for dir := path.Dir(p); !j.dirs[dir]; dir = path.Dir(dir) {
			j.dirs[dir] = true
		}
	}
	res := Result{Skipped: make([]int, len(skips))}
	for _, p := range slices.Sorted(slices.Values(tracked)) {
		if path.Ext(p) != markdownExt {
			continue
		}
		// A file under two skips counts for the first.
		if i := slices.IndexFunc(skips, func(s Skip) bool { return s.covers(p) }); i >= 0 {
			res.Skipped[i]++
			continue
		}
		if err := j.judgeFile(p, &res); err != nil {
			return Result{}, err
		}
	}
	if res.Files == 0 {
		return Result{}, errors.New("no markdown file to judge")
	}
	return res, nil
}

// judgeFile adds the links and findings of the markdown file p to res.
func (j judge) judgeFile(p string, res *Result) error {
	doc, err := j.read(p)
	if err != nil {
		return err
	}
	res.Files++
	for _, l := range doc.links {
		if scheme.MatchString(l.target) {
			continue
		}
		res.Links++
		fault, err := j.fault(p, l.target)
		if err != nil {
			return err
		}
		if fault != "" {
			finding := fmt.Sprintf("%s:%d: link %q: %s", p, l.line, l.target, fault)
			res.Findings = append(res.Findings, finding)
		}
	}
	return nil
}

func (j judge) read(p string) (document, error) {
	if doc, ok := j.docs[p]; ok {
		return doc, nil
	}
	body, err := fs.ReadFile(j.fsys, p)
	if err != nil {
		return document{}, fmt.Errorf("read %s: %w", p, err)
	}
	doc := parse(string(body))
	j.docs[p] = doc
	return doc, nil
}

// split is the path and the anchor of a relative link target, decoded, without a query.
func split(target string) (file, anchor string, err error) {
	file, anchor, _ = strings.Cut(target, "#")
	file, _, _ = strings.Cut(file, "?")
	if file, err = url.PathUnescape(file); err != nil {
		return "", "", fmt.Errorf("the path is not validly percent-encoded: %w", err)
	}
	if anchor, err = url.PathUnescape(anchor); err != nil {
		return "", "", fmt.Errorf("the anchor is not validly percent-encoded: %w", err)
	}
	return file, anchor, nil
}

// resolve is the path from the root that file, written in from, names.
func resolve(from, file string) string {
	switch {
	case file == "":
		return from
	case strings.HasPrefix(file, "/"):
		return path.Clean("." + file)
	default:
		return path.Join(path.Dir(from), file)
	}
}

// fault says what is wrong with the relative link target written in from, or "" for nothing.
func (j judge) fault(from, target string) (string, error) {
	file, anchor, decodeErr := split(target)
	if decodeErr != nil {
		return decodeErr.Error(), nil
	}
	to := resolve(from, file)
	if !j.tracked[to] && !j.dirs[to] {
		return to + " is not a tracked file or directory", nil
	}
	if anchor == "" || !j.tracked[to] || path.Ext(to) != markdownExt {
		return "", nil
	}
	doc, err := j.read(to)
	if err != nil {
		return "", err
	}
	if !doc.anchors[anchor] {
		return to + " has no heading with the anchor #" + anchor, nil
	}
	return "", nil
}

// Run judges the tree, prints what each skip exempted and every finding, and returns the exit
// status.
func Run(fsys fs.FS, tracked []string, skips []Skip, out, errOut io.Writer) int {
	res, err := Judge(fsys, tracked, skips)
	if err != nil {
		fmt.Fprintf(errOut, "✗ doc-links: %v\n", err)
		return ExitCannotRun
	}
	for i, s := range skips {
		fmt.Fprintf(out, "SKIPPED: %d markdown file(s) under %s (%s)\n",
			res.Skipped[i], s.Prefix, s.Reason)
	}
	if len(res.Findings) > 0 {
		for _, f := range res.Findings {
			fmt.Fprintf(errOut, "✗ %s\n", f)
		}
		fmt.Fprintf(errOut, "✗ doc-links: %d dead link(s) over %d link(s) in %d file(s)\n",
			len(res.Findings), res.Links, res.Files)
		return ExitFailed
	}
	fmt.Fprintf(out, "DOC-LINKS-OK: %d relative link(s) in %d markdown file(s) lead somewhere\n",
		res.Links, res.Files)
	return ExitOK
}
