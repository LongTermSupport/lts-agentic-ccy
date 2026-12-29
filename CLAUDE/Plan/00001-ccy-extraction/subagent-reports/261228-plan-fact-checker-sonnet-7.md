# Fact check: Plan 00001 tasks 2.9 to 2.17

Scope: the rows the diff adds to `PLAN.md`. Judged by reading the code at `b5f6c4cd5` plus the
uncommitted case in `qa/doclinks/doclinks_test.go`. `markdown.go`, `doclinks.go` and
`main.go` are unchanged from that commit. No Go command was run, so every behaviour verdict
rests on reading.

18 claims: 11 verified, 6 refuted, 1 unverifiable.

## Refuted claims

Most consequential first. None of the described code defects in 2.9 to 2.13 is disproved: the
errors are one stated fact and five line citations.

1. **Task 2.17, "its markdown all came with the daemon install (`2978e0a57`)".** Two tracked
   files under `.claude/` came later, by daemon upgrades:
   `agents/hooks-daemon-branch-reject-reviewer.md` (`acda2f2c3`) and
   `agents/hooks-daemon-branch-reject-decider.md` (`0654df3bb`). Change: say the markdown came
   with the daemon install and its upgrades. The conclusion that the skip reason holds is not
   affected.
2. **Task 2.11, `doclinks.go` (134-144).** Those lines are the end of `judgeFile` and most of
   `read`. The skip is at lines 97-101 and the `SKIPPED:` count is printed at 205-208. Change:
   cite 97-101 and 205-208.
3. **Task 2.9, `opensFence` (57).** Line 57 trims a carriage return. `opensFence` is defined at
   line 95 and called at line 64; the lines that drop fenced text are 58-63.
4. **Task 2.10, `scheme` (32).** It is line 31; line 32 is blank.
5. **Task 2.12, `parse` (69).** Line 69 is the heading match. Links are collected at line 68.
6. **Task 2.13, `atxHeading` (37).** It is line 36; line 37 is `setextRule`.

## Wording that is wider than the code

These are counted as verified, but the fixes and fixtures should allow for them.

- 2.10: only a first segment shaped like a scheme passes (a letter, then letters, digits, `+`,
  `.` or `-`). `my_notes:v2.md` is judged.
- 2.11: the count is of markdown files, so a skip that covers only other files also gives 0, and
  so does one wholly shadowed by an earlier skip. All skips in the stage are a fix's live input:
  check that each counts above 0 before making 0 a refusal.
- 2.12: an indented inline link is judged. A reference definition indented four spaces is not
  (`referenceLink` allows at most three).
- 2.13: a heading on the list marker's line gives no anchor. A heading on a later line of the
  item, indented up to three spaces, does match `atxHeading` and gives one.
- 2.17: the added case records behaviour that already holds, so it cannot have been red first,
  although the text above the rows says each case is fixed with such a fixture.

## Table

| #   | Claim                                                                                                  | Verdict           | Evidence                                                                                                                                     |
| --- | ------------------------------------------------------------------------------------------------------ | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | 2.9: "`markdown.go` `opensFence` (57)"                                                                 | REFUTED           | Defined at `markdown.go:95`, called at `:64`                                                                                                 |
| 2   | 2.9: "after a fence that is never closed, no link is judged and nothing says so"                       | VERIFIED          | `markdown.go:58-63` skips every line while `fence` is set; `parse` returns at `:81` with no check of it                                      |
| 3   | 2.10: "`doclinks.go` `scheme` (32)"                                                                    | REFUTED           | `doclinks.go:31`                                                                                                                             |
| 4   | 2.10: "(`notes:v2.md`) is taken for a URL and passes"                                                  | VERIFIED          | The regexp at `doclinks.go:31` matches `notes:`; `:120-121` skips the link uncounted                                                         |
| 5   | 2.11: "`doclinks.go` (95-99, 134-144)"                                                                 | REFUTED           | Lines 134-144 are `judgeFile`'s end and `read`                                                                                               |
| 6   | 2.11: "a skip that covers no file ... passes with a count of 0"                                        | VERIFIED          | `doclinks.go:92, 98-101, 205-208`; nothing tests a count for 0, and `:106` counts judged files only                                          |
| 7   | 2.11: "no test holds that"                                                                             | VERIFIED          | `doclinks_test.go` skip tests assert counts of 2 (`:136`, `:164`); `markdown_test.go` has no skip                                            |
| 8   | 2.12: "`markdown.go` `parse` (69)"                                                                     | REFUTED           | Links are collected at `markdown.go:68`                                                                                                      |
| 9   | 2.12: "a link in an indented code block, or in a fence inside a quote, is judged"                      | VERIFIED          | `markdown.go:68` has no indent test; `opensFence` (`:96-98`) trims spaces only, so a line starting `>` opens none                            |
| 10  | 2.13: "`markdown.go` `atxHeading` (37)"                                                                | REFUTED           | `markdown.go:36`                                                                                                                             |
| 11  | 2.13: quote, list item and HTML `id` "give no anchor, so a link to one is called dead"                 | VERIFIED          | `markdown.go:36` allows only spaces before `#`; `:88` bars `>`, `-`, `*`, `+` from setext; no code reads `id`; `doclinks.go:191-192` reports |
| 12  | 2.14: a link through a tracked directory symlink or into a submodule is "called not tracked" (182-185) | VERIFIED          | `doclinks.go:181-182` against `:86-91`: the listed entry is in `tracked`, no path below it is in `tracked` or `dirs`                         |
| 13  | 2.14: "the repository has neither"                                                                     | VERIFIED          | `git ls-files -s` shows no mode 120000 or 160000 entry                                                                                       |
| 14  | 2.15: "anchors are compared by case and the package doc does not say so" (192)                         | VERIFIED          | Exact map lookup `doclinks.go:191`, slugs lower-cased `markdown.go:151`; package doc `:1-6` has no word on case                              |
| 15  | 2.16: `main.go` "has no test" (flags, argument, closed stdout, `git`)                                  | VERIFIED          | The directory holds only `main.go`; `version_test.go:96` checks only its text for `AnswersVersion(`                                          |
| 16  | 2.17: the HTML case is in `TestPasses`                                                                 | VERIFIED          | `doclinks_test.go:87`, uncommitted; `linksOf` (`markdown.go:114-123`) matches neither attribute. Not run                                     |
| 17  | 2.17: ".claude/ ... markdown all came with the daemon install (`2978e0a57`)"                           | REFUTED           | `git log --diff-filter=A -- '.claude/*.md'` also lists `acda2f2c3` and `0654df3bb`                                                           |
| 18  | 2.17: "What a docs-only run does rests on go-qa-ci"                                                    | UNVERIFIABLE-HERE | `go-qa.toml:185-186` and task 2.8 say so; go-qa-ci's workflow at the pinned version would settle it                                          |
