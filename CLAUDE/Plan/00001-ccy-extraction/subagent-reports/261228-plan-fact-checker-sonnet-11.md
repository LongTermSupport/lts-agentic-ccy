# Fact check: PLAN.md, task rows 2.9 to 2.16

Scope: the claims the diff adds or changes, judged against the code at HEAD (`f7812bcba`).
No Go command was run: behaviour verdicts come from reading the code and tests.

## Refuted

Most consequential first. Each is a sentence that says more than the code does.

1. **Task 2.12, "An indented code block outside a list ... hold[s] no links."**
   `indentedCode` (`qa/doclinks/markdown.go:87-104`) starts a block only after a blank line, and
   tests the raw line, quote markers included. Links in these indented code blocks are judged:

```text
# Heading
    [a](gone.md)

> text
>
>     [a](gone.md)
```

The plan should either narrow the row (unquoted, after a blank line) or keep the two cases
open. Either would give a dead-link finding for text that is code.

2. **Task 2.13, "A heading in a quote or on a list marker's line ... give[s] an anchor."**
   True of `#` headings only (`headingText`, `markdown.go:120-127`). A setext heading (underlined)
   in a quote gets no anchor: `plainParagraphLine` rejects a line starting with `>`
   (`markdown.go:172-175`), and `setextRule` is matched against the raw line (`markdown.go:155`).
   The same holds for one starting on a list marker's line. A link to such a heading is called
   dead. The row should say `#` heading, or keep the setext case open.

3. **Task 2.9, "A code fence that nothing closes is a finding."**
   Only an unquoted one: `markdown.go:163` requires `code.fenceDepth == 0`. A fence opened in a
   quote that runs to the end of the file, with no closing marks, gives no finding. No link is
   lost that way, so only the wording changes ("An unquoted code fence ..."). The package doc
   (`doclinks.go:5-6`) has the same unqualified sentence.

## All claims

| #   | Claim (quoted)                                                                 | Verdict           | Evidence                                                                                                                           |
| --- | ------------------------------------------------------------------------------ | ----------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "cases found by a second reading of `b5f6c4cd5`"                               | VERIFIED          | `git log` shows `b5f6c4cd5`. That a reading took place is not a tree fact.                                                         |
| 2   | "The fixtures of 2.9 to 2.14 were red first"                                   | VERIFIED          | `ae4845b12` adds tests alone, `07efc0201` the code after it. By reading the earlier code, each of 2.9 to 2.14 has a case it fails. |
| 3   | "(CI 52290095105, both architectures)"                                         | UNVERIFIABLE-HERE | The CI run's record would settle it.                                                                                               |
| 4   | "2.15 and 2.16 test behaviour already there"                                   | VERIFIED          | Anchor lookup was exact before `07efc0201`; `f7812bcba` changes no non-test Go file.                                               |
| 5   | 2.9: "A code fence that nothing closes is a finding."                          | REFUTED           | `markdown.go:163`; see above.                                                                                                      |
| 6   | 2.10: "refused unless it is a URL (`scheme://`, `//`, `mailto:`, `tel:`)"      | VERIFIED          | `doclinks.go:36-37`, `137`, `193-195`; tests `doclinks_test.go:55`, `88`, `96`.                                                    |
| 7   | 2.11: "A skip that covers no markdown file is a finding."                      | VERIFIED          | `doclinks.go:116-121`; test `doclinks_test.go:192-203`.                                                                            |
| 8   | 2.12: "An indented code block outside a list ... hold[s] no links."            | REFUTED           | `markdown.go:87-104`; see above.                                                                                                   |
| 9   | 2.12: "a fence inside a quote, hold[s] no links"                               | VERIFIED          | `markdown.go:64-82`; test `doclinks_test.go:98`.                                                                                   |
| 10  | 2.13: "A heading in a quote or on a list marker's line ... give[s] an anchor." | REFUTED           | `markdown.go:150-160`, `172-175`; see above.                                                                                       |
| 11  | 2.13: "an HTML `id` and an `<a name>` give an anchor"                          | VERIFIED          | `markdown.go:48-49`, `147-149`; quoted values only. `id` is tested (`doclinks_test.go:101`).                                       |
| 12  | 2.14: "A link through a tracked symlink or into a submodule passes"            | VERIFIED          | `doclinks.go:223-245`; through a symlink only if the target exists. Test `doclinks_test.go:206-226`.                               |
| 13  | 2.14: "an anchor there is not judged"                                          | VERIFIED          | `doclinks.go:201-207` returns before the anchor check.                                                                             |
| 14  | 2.15: "The package doc says anchors are compared by case, with a case for it." | VERIFIED          | `doclinks.go:3-4`; `doclinks_test.go:56`.                                                                                          |
| 15  | 2.16: "tests of the refused arguments, a closed stdout, a directory that is no | VERIFIED          | `qa/cmd/qa-doc-links/main_test.go:14-21`, `23-32`, `44-60`; `closedstdout_test.go:14-17`.                                          |
|     | repository and the tracked list"                                               |                   |                                                                                                                                    |

## Noted beside the claims

No test has an `<a name>` case: `git grep -n -E '<a name|a name=' HEAD -- qa` finds only an
unrelated comment in `qa/rules/testdata/`. Row 2.13 names it, so its behaviour has no fixture,
red or otherwise.
