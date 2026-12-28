# Fact check: PLAN.md tasks 2.18 and 2.23

Scope: the claims added or changed by the diff. Behaviour was traced by reading
`qa/doclinks`; no code was run. What a reader sees is judged by CommonMark's block rules,
which nothing in this tree can check. CI run results cannot be checked from this tree.

14 claims: 12 verified, 0 refuted, 2 unverifiable.

## Refuted

None.

## All claims

In the inputs below `\n` is a line break. Line numbers are in `qa/doclinks/markdown.go`
unless the test file is named.

| #   | Claim                                                                                      | Verdict           | Evidence                                                                                                    |
| --- | ------------------------------------------------------------------------------------------ | ----------------- | ----------------------------------------------------------------------------------------------------------- |
| 1   | 2.18: the four named cases of `TestPasses` pass                                            | VERIFIED          | `doclinks_test.go:106-109`; traced through lines 88-105, 155-159 and 178-192                                |
| 2   | 2.18: a rule outside the quote and one outside the list item give no anchor (two refusals) | VERIFIED          | `doclinks_test.go:61-62`; lines 188-189 compare the depth and require the indent                            |
| 3   | 2.18: "Red first: CI 52330483814, both architectures, the four"                            | UNVERIFIABLE-HERE | The CI run's jobs would settle it. `bda0e02f6` adds the four cases                                          |
| 4   | 2.18: "the two went red under planted faults (CI 52334137497, 52334195957)"                | UNVERIFIABLE-HERE | The CI runs would settle it. `b379fd628` drops the depth test and `302c65c37` the indent test               |
| 5   | 2.23: "The stage reads lines, not CommonMark blocks"                                       | VERIFIED          | Lines 141-161: one line at a time, with a little state carried over                                         |
| 6   | Judged: indented code opening a quote right after a paragraph                              | VERIFIED          | `text\n>     [a](gone.md)`: line 95 finds neither `blank` nor `indented`                                    |
| 7   | Judged: the same in a quote that follows a list item with no blank line                    | VERIFIED          | `- item\n> text\n>\n>     [a](gone.md)`: `inList` stays set (lines 95-101)                                  |
| 8   | Judged: after a heading that ends a list with no blank line before it                      | VERIFIED          | `- item\n# H\n    [a](gone.md)`: line 100 needs `blank`, so `inList` stays set                              |
| 9   | No anchor: a setext heading whose text starts with a mark such as `*`                      | VERIFIED          | Line 199 refuses a first byte among `-*+>\|#`                                                               |
| 10  | No anchor: a setext heading whose continuation is indented four columns                    | VERIFIED          | `- item\n\n    Title\n    ---`: line 198 returns no text for the indent                                     |
| 11  | No anchor: a setext heading in a quote opened on a list marker's line                      | VERIFIED          | `- > T\n  > ---`: the text after the marker starts with `>` (lines 179-181, 199)                            |
| 12  | Wrong anchor: a setext heading of several lines gives the last line's                      | VERIFIED          | Line 161 keeps only the line above                                                                          |
| 13  | Wrong anchor: a rule outside a list item under its continuation line gives one             | VERIFIED          | `- item\n  more\n---\n[a](#more)`: the continuation has indent 0, so lines 188-192 take the rule            |
| 14  | A CommonMark parser is a new dependency                                                    | VERIFIED          | No `go.mod` under `qa` names one; the root module's `go.mod:31` has `goldmark`, indirect, in another module |
