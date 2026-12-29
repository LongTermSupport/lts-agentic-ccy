package doclinks_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/doclinks"
)

// tree writes files under a temporary directory and returns it with their paths.
func tree(t *testing.T, files map[string]string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	var tracked []string
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		tracked = append(tracked, name)
	}
	slices.Sort(tracked)
	return root, tracked
}

const target = "# Title\n\n## Getting started\n\n## Getting started\n\n" +
	"## `--teams` — the *agent* team bus\n\n## A session's `status_line`\n\n" +
	"## The _quick_ [way](b.md) in\n\nSetext heading\n--------------\n\n" +
	"```bash\n# not a heading\n```\n"

func TestRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body, want string
	}{
		{"a file that is not there", "[a](gone.md)", "docs/gone.md is not a tracked file or directory"},
		{"a path out of the repository", "[a](../../x.md)", "../x.md is not a tracked file or directory"},
		{
			"a file that exists, a heading that does not",
			"[a](b.md#gone)", "no heading with the anchor #gone",
		},
		{"an anchor of this file", "# One\n\n[a](#two)", "no heading with the anchor #two"},
		{"a comment in a code fence is no heading", "[a](b.md#not-a-heading)", "#not-a-heading"},
		{"a repeat past the last one", "[a](b.md#getting-started-2)", "#getting-started-2"},
		{"an image", "![a](gone.png)", "docs/gone.png is not a tracked"},
		{"a reference definition", "[a]: gone.md", "docs/gone.md is not a tracked"},
		{"a fence never closed", "```\n[a](gone.md)", "code fence that is never closed"},
		{"a path that reads as a scheme", "[a](notes:v2.md)", "reads as a URL scheme"},
		{"a URL of a scheme not listed", "[a](magnet:?xt=urn:x)", "reads as a URL scheme"},
		{"an anchor in another case", "[a](b.md#Getting-started)", "#Getting-started"},
		{"an indented line of a list item", "- item\n\n    [a](gone.md)", "docs/gone.md"},
		{"an indented line of a paragraph", "text\n    [a](gone.md)", "docs/gone.md"},
		{"a link past the end of a quoted fence", "> ```\n\n[a](gone.md)", "docs/gone.md"},
		{"a rule outside the quote", "> Quoted\n---\n\n[a](#quoted)", "#quoted"},
		{"a rule outside the list item", "- Listed\n---\n\n[a](#listed)", "#listed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, tracked := tree(t, map[string]string{"docs/a.md": c.body, "docs/b.md": target})
			res, err := doclinks.Judge(os.DirFS(root), tracked, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Findings) != 1 || !strings.Contains(res.Findings[0], c.want) {
				t.Fatalf("findings %q, want one holding %q", res.Findings, c.want)
			}
		})
	}
}

func TestPasses(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, body string }{
		{"a file beside", "[a](b.md)"},
		{"a file above, and a directory", "[a](../README.md) [b](../docs/) [c](/docs/b.md)"},
		{"a heading", "[a](b.md#getting-started)"},
		{"a repeated heading", "[a](b.md#getting-started-1)"},
		{"code and punctuation in a heading", "[a](b.md#--teams--the-agent-team-bus)"},
		{"an underscore in code is kept", "[a](b.md#a-sessions-status_line)"},
		{"emphasis and a link in a heading", "[a](b.md#the-quick-way-in)"},
		{"a setext heading", "[a](b.md#setext-heading)"},
		{"an anchor of this file", "# One two\n\n[a](#one-two)"},
		{"a URL with a scheme", "[a](https://example.invalid/gone.md) [b](mailto:a@example.invalid)"},
		{"a link in a code fence", "```\n[a](gone.md)\n```"},
		{"a link in a tilde fence", "~~~~\n```\n[a](gone.md)\n~~~~"},
		{"a link in a code span", "write `[a](gone.md)` like this"},
		{"a link in a comment", "<!-- [a](gone.md) -->"},
		{"an HTML link is not judged", `<a href="gone.md">a</a> <img src="gone.png">`},
		{"a line anchor into a file that is not markdown", "[a](../main.go#L3)"},
		{"a title and angle brackets", `[a](<b.md> "B") [c](b.md 'B')`},
		{"a file with a colon, written as a path", "[a](./notes:v2.md)"},
		{"an indented code block", "text\n\n    [a](gone.md)\n\n    [b](gone.md)"},
		{"a fence in a quote", "> ```\n> [a](gone.md)\n> ```"},
		{"a heading in a quote", "> ## Quoted\n\n[a](#quoted)"},
		{"a heading on a list marker's line", "- ## Listed\n\n[a](#listed)"},
		{"an HTML id", "<a id=\"here\"></a> <h2 id='there'>x</h2>\n\n[a](#here) [b](#there)"},
		{"the name of an HTML anchor", "<a name=\"named\"></a>\n\n[a](#named)"},
		{"indented code in a quote", "> text\n>\n>     [a](gone.md)"},
		{"indented code right after a heading", "# One\n    [a](gone.md)"},
		{"a setext heading in a quote", "> Quoted setext\n> ---\n\n[a](#quoted-setext)"},
		{"a setext heading in a list item", "- Listed setext\n  ---\n\n[a](#listed-setext)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, tracked := tree(t, map[string]string{
				"docs/a.md": c.body, "docs/b.md": target, "README.md": "x", "main.go": "x",
				"docs/notes:v2.md": "x",
			})
			res, err := doclinks.Judge(os.DirFS(root), tracked, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Findings) != 0 {
				t.Fatalf("findings %q, want none", res.Findings)
			}
		})
	}
}

func TestAnUntrackedFileIsNoTarget(t *testing.T) {
	t.Parallel()
	root, _ := tree(t, map[string]string{"a.md": "[b](b.md)", "b.md": "x"})
	res, err := doclinks.Judge(os.DirFS(root), []string{"a.md"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 1 {
		t.Fatalf("findings %q, want one", res.Findings)
	}
}

func TestASkipExemptsItsOwnLinksAndIsCounted(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{
		"a.md": "[j](old/j.md#gone)", "old/j.md": "[x](gone.md)", "old/k.md": "[x](gone.md)",
	})
	skip, err := doclinks.ParseSkip("old/=history, never edited")
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := doclinks.Run(os.DirFS(root), tracked, nil, []doclinks.Skip{skip}, &out, &errOut)
	if code != doclinks.ExitFailed {
		t.Fatalf("exit %d, want %d: a link into a skipped file is still judged",
			code, doclinks.ExitFailed)
	}
	want := "SKIPPED: 2 markdown file(s) under old/ (history, never edited)\n"
	if out.String() != want {
		t.Fatalf("stdout %q, want %q", out.String(), want)
	}
	named := strings.Contains(errOut.String(), `a.md:1: link "old/j.md#gone"`)
	if !named || strings.Contains(errOut.String(), "old/k.md") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

func TestASkipMayNameADirectoryAtAnyDepth(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{
		"plans/1/PLAN.md":               "[x](gone.md)",
		"plans/1/JOURNAL/j.md":          "[x](gone.md)",
		"plans/done/2/JOURNAL/day/k.md": "[x](gone.md)",
		"JOURNAL/elsewhere.md":          "[x](gone.md)",
		"plans/1/JOURNAL.md":            "[x](gone.md)",
		"plans/1/OLDJOURNAL/x.md":       "[x](gone.md)",
	})
	skip, err := doclinks.ParseSkip("plans/**/JOURNAL/=entries are never edited")
	if err != nil {
		t.Fatal(err)
	}
	res, err := doclinks.Judge(os.DirFS(root), tracked, nil, []doclinks.Skip{skip})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Skipped, []int{2}) {
		t.Errorf("skipped %v, want the two journal files", res.Skipped)
	}
	var files []string
	for _, f := range res.Findings {
		file, _, _ := strings.Cut(f, ":")
		files = append(files, file)
	}
	want := []string{
		"JOURNAL/elsewhere.md", "plans/1/JOURNAL.md", "plans/1/OLDJOURNAL/x.md", "plans/1/PLAN.md",
	}
	if !slices.Equal(files, want) {
		t.Errorf("findings in %v, want %v", files, want)
	}
}

func TestASkipThatCoversNothingIsAFinding(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{"a.md": "x", "old/j.txt": "x"})
	skips := []doclinks.Skip{{Prefix: "old/", Reason: "r"}}
	res, err := doclinks.Judge(os.DirFS(root), tracked, nil, skips)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0], "old/ covers no markdown file") {
		t.Fatalf("findings %q, want the skip that covers nothing", res.Findings)
	}
}

// A tracked symlink to a directory and a submodule are each one entry of the tracked list.
func TestALinkThroughASymlinkOrASubmodule(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{
		"a.md": "[a](link/x.md) [b](sub/y.md) [c](link/gone.md) [d](real/x.md/z)" +
			" [e](absent/y.md)", // a submodule whose directory is not there
		"real/x.md":  "x",
		"sub/.empty": "x",
	})
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	tracked = append(slices.DeleteFunc(tracked, func(p string) bool { return p == "sub/.empty" }),
		"link", "sub", "absent")
	res, err := doclinks.Judge(os.DirFS(root), tracked, []string{"sub", "absent"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 2 || !strings.Contains(res.Findings[0], "link/gone.md") ||
		!strings.Contains(res.Findings[1], "real/x.md/z") {
		t.Fatalf("findings %q, want link/gone.md and real/x.md/z alone", res.Findings)
	}
}

func TestALinkUnderADeletedFileIsRefused(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{"a.md": "[x](gone.txt/y.md)"})
	// Tracked, and not in the working tree.
	tracked = append(tracked, "gone.txt")
	res, err := doclinks.Judge(os.DirFS(root), tracked, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0], "gone.txt/y.md") {
		t.Fatalf("findings %q, want gone.txt/y.md", res.Findings)
	}
}

func TestRunPassesAndCannotRun(t *testing.T) {
	t.Parallel()
	root, tracked := tree(t, map[string]string{"a.md": "[a](a.md)"})
	var out, errOut bytes.Buffer
	code := doclinks.Run(os.DirFS(root), tracked, nil, nil, &out, &errOut)
	if code != doclinks.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	code = doclinks.Run(os.DirFS(root), nil, nil, nil, &out, &errOut)
	if code != doclinks.ExitCannotRun {
		t.Fatalf("nothing to judge exited %d", code)
	}
	code = doclinks.Run(os.DirFS(root), []string{"gone.md"}, nil, nil, &out, &errOut)
	if code != doclinks.ExitCannotRun {
		t.Fatalf("an unreadable file exited %d", code)
	}
}

func TestASkipNeedsADirectoryAndAReason(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"", "old/", "old=reason", "old/= "} {
		if _, err := doclinks.ParseSkip(arg); err == nil {
			t.Errorf("ParseSkip(%q) accepted it", arg)
		}
	}
}
