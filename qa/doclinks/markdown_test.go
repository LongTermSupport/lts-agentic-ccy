package doclinks

import "testing"

func TestSlugIsGitHubs(t *testing.T) {
	t.Parallel()
	cases := []struct{ heading, want string }{
		{"Getting started", "getting-started"},
		{"`--teams` — the agent team bus", "--teams--the-agent-team-bus"},
		{
			"`CLAUDE_CODE_AUTO_COMPACT_WINDOW` — the ceiling",
			"claude_code_auto_compact_window--the-ceiling",
		},
		{"3. Allowed hostnames — restricting `ccy`", "3-allowed-hostnames--restricting-ccy"},
		{"Ctrl+Z and the _supervisor_", "ctrlz-and-the-supervisor"},
		{"snake_case stays", "snake_case-stays"},
		{"A [link](x.md) and <b>a tag</b>", "a-link-and-a-tag"},
	}
	for _, c := range cases {
		if got := slug(c.heading); got != c.want {
			t.Errorf("slug(%q) = %q, want %q", c.heading, got, c.want)
		}
	}
}

func TestParseCountsLinesPastACommentAndAFence(t *testing.T) {
	t.Parallel()
	doc := parse("<!--\n# no\n-->\n```\n# no\n```\n# Yes\n[a](b.md)\n")
	if len(doc.anchors) != 1 || !doc.anchors["yes"] {
		t.Errorf("anchors %v, want yes alone", doc.anchors)
	}
	if len(doc.links) != 1 || doc.links[0] != (link{line: 8, target: "b.md"}) {
		t.Errorf("links %v, want b.md on line 8", doc.links)
	}
}
