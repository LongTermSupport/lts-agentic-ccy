# Fact check: PLAN.md, `doc-links` rows 2.9 to 2.13 and 2.17 as changed

Scope: the claims that the change to the `doc-links` rows adds or alters. Rows 2.14 to 2.16 are
unaltered and not checked. Code was read, not run. `git diff --stat b5f6c4cd5 HEAD` shows one
added line in `qa/doclinks/doclinks_test.go` and no other change under `qa/`, so the line numbers
cited for `doclinks.go` and `markdown.go` hold.

## Claims

| #   | Quoted claim                                                                                                                                     | Verdict  | Evidence                                                                                                                                                     |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------ | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | 2.9: "`markdown.go` `parse` (58-64)"                                                                                                             | VERIFIED | `markdown.go:58-63` skips fenced lines, `:64` opens a fence (`:64-67`), inside `parse`                                                                       |
| 2   | 2.9: "after a fence that is never closed, no link is judged and nothing says so"                                                                 | VERIFIED | `markdown.go:58-63` continues while `fence != ""`; `:81` returns with no check of `fence`                                                                    |
| 3   | 2.10: "`doclinks.go` `scheme` (31)"                                                                                                              | VERIFIED | `doclinks.go:31`                                                                                                                                             |
| 4   | 2.10: "a relative target whose first segment is shaped like a scheme (`notes:v2.md`) is taken for a URL and passes"                              | VERIFIED | the pattern at `doclinks.go:31` matches `notes:`; `:120-122` skips the link                                                                                  |
| 5   | 2.11: "`doclinks.go` (97-101, 205-208)"                                                                                                          | VERIFIED | `:97-101` counts skipped files, `:205-208` prints the counts                                                                                                 |
| 6   | 2.11: "a skip that covers no markdown file, as a mistyped prefix does, passes with a count of 0"                                                 | VERIFIED | nothing in `doclinks.go:79-109` or `:199-220` refuses a zero count                                                                                           |
| 7   | 2.11: "no test holds that"                                                                                                                       | VERIFIED | no zero count is asserted in `doclinks_test.go`; `git ls-files qa/cmd/qa-doc-links` lists `main.go` alone                                                    |
| 8   | 2.12: "`markdown.go` `parse` (68): an inline link in an indented code block ... is judged"                                                       | VERIFIED | `markdown.go:68` calls `linksOf` with no indent check; `inlineLink` (`:32`) is unanchored                                                                    |
| 9   | 2.12: "or in a fence inside a quote, is judged"                                                                                                  | VERIFIED | `opensFence` (`:96-99`) trims spaces only, so `>` hides the fence                                                                                            |
| 10  | 2.13: "`markdown.go` `atxHeading` (36)"                                                                                                          | VERIFIED | `markdown.go:36`                                                                                                                                             |
| 11  | 2.13: "a heading inside a quote or on a list marker's line ... give no anchor"                                                                   | VERIFIED | `:36` allows only up to 3 spaces before `#`; `:88` bars `>`, `-`, `*`, `+` lines from setext text                                                            |
| 12  | 2.13: "an HTML `id` anchor, give no anchor, so a link to one is called dead"                                                                     | VERIFIED | anchors come only from `addAnchor` (`:70`, `:75`); `doclinks.go:191-192` reports the rest                                                                    |
| 13  | 2.17: "has its case in `TestPasses`"                                                                                                             | VERIFIED | `doclinks_test.go:87`                                                                                                                                        |
| 14  | 2.17: "which records behaviour the stage already had"                                                                                            | VERIFIED | `e2919f64b` adds the case and changes no non-test file under `qa/`                                                                                           |
| 15  | 2.17: "The skip reason for `.claude/` holds: its markdown came with the daemon install and its upgrades (`2978e0a57`, `acda2f2c3`, `0654df3bb`)" | VERIFIED | 34 tracked files; `git log --name-status -- '.claude/*.md'` shows 32 added by `2978e0a57`, 1 by `acda2f2c3`, 1 by `0654df3bb`; reason at `qa/go-qa.toml:196` |

## Refuted claims

None.

## Remarks, not verdicts

- `PLAN.md:220-221` is a broken sentence: "(line numbers as of that commit), each" is followed by
  "2.9 to 2.16 are each fixed". The first line kept its old ending when the second was rewritten.
- "2.9 to 2.16 are each fixed with a fixture that is red first" cannot hold for the case of task
  2.15: anchors are already compared by case (`doclinks.go:191`), so a case for it passes at once.
  Tests for task 2.16 of behaviour `main.go` already has would likewise pass at once.
- The condition in task 2.11 ("every skip in the stage is shown to count above 0") has files behind
  it today: tracked markdown is listed under `.claude/` (34), `CLAUDE/core/` (4) and the plan
  journals. The stage's own printed counts were not observed here.
