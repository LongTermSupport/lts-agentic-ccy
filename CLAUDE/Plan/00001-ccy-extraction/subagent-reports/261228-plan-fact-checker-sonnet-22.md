# Fact check: PLAN.md tasks 2.18, 2.22 and 2.23

Scope: the claims added or changed by the diff. Behaviour was traced by reading
`qa/doclinks` and `qa/cmd/qa-doc-links`; no code was run, so each counter-example below is
read from the code. CI run results cannot be checked from this tree.

18 claims: 10 verified, 4 refuted, 4 unverifiable.

## Refuted, most consequential first

In the inputs below `\n` is a line break.

**Claim 3 (task 2.18, ticked): a one-line setext heading in a quote or list item gives its
anchor.** Not for every such heading. `plainParagraphLine` (`qa/doclinks/markdown.go:196-202`)
returns nothing for a line that starts with any of `-*+>|#`, so
`> *Emphasised* title\n> ---` gives no anchor and a live link to it is refused. A continuation
line indented four columns (`10. item\n\n    Title\n    ---`) gives none either.
Effect on the plan: narrow the sentence, or list these under 2.23 or fix them.

**Claim 1 (task 2.18, ticked): a link in an indented code block passes after a blank quoted
line in a quote.** Not when the quote follows a list item with no blank line between:
`- item\n> text\n>\n>     [a](gone.md)`. `inList` stays true, since only a blank line followed
by an unindented line clears it (`markdown.go:95-102`), so the link is judged.
Effect: the sentence needs "outside a list", as the heading half has, and 2.23 does not list
this case.

**Claim 16 (task 2.23): a setext heading in a quote inside a list item gives none.** True when
the quote opens on the marker's line (`- > T\n  > ---`). False for
`- item\n  > T\n  > ---`: `quoteMarker` allows up to three leading spaces (`markdown.go:45`),
both lines have depth 1 and indent 0, and `underlinedBy` returns `T`.
Effect: the open case is narrower than written; a red case built on the second form would pass.

**Claim 14 (task 2.23): indented code that follows a heading that ends a list is judged.** True
with no blank line before the heading (`- item\n# H\n    [a](gone.md)`). With one
(`- item\n\n# H\n    [a](gone.md)`) the heading line clears `inList` (`markdown.go:100-101`),
`parse` sets `blank` (`markdown.go:158`), and the link is not judged.
Effect: say "a heading that ends a list with no blank line before it".

## All claims

| #   | Claim                                                                                                 | Verdict           | Evidence                                                                                    |
| --- | ----------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------- |
| 1   | "A link in an indented code block passes after a blank quoted line in a quote"                        | REFUTED           | See above; the plain case is at `doclinks_test.go:106`                                      |
| 2   | "and right after a heading outside a list"                                                            | VERIFIED          | `markdown.go:95-97,155-159`; `doclinks_test.go:107`                                         |
| 3   | "A one-line underlined (setext) heading in a quote or list item gives its anchor"                     | REFUTED           | See above; the plain cases are at `doclinks_test.go:108-109`                                |
| 4   | "a rule outside the quote ... gives none"                                                             | VERIFIED          | `markdown.go:189` compares depth; `doclinks_test.go:61`                                     |
| 5   | "or under the text on the list marker's line, gives none" (a rule outside the item)                   | VERIFIED          | `markdown.go:188-189` requires the indent; `doclinks_test.go:62`                            |
| 6   | "Red first: CI 52330483814, both architectures" (2.18)                                                | UNVERIFIABLE-HERE | The CI run's jobs would settle it. `bda0e02f6` adds the cases before the fix `1bb6519ce`    |
| 7   | "the rule's two cases went red under planted faults (CI 52334137497, 52334195957)"                    | UNVERIFIABLE-HERE | The CI runs would settle it. Plants `b379fd628` and `302c65c37` exist and are reverted      |
| 8   | "A submodule is told by its index mode"                                                               | VERIFIED          | `qa/cmd/qa-doc-links/main.go` reads `ls-files --stage` and mode `160000`; `doclinks.go:234` |
| 9   | "a link under a tracked file deleted in the working tree is refused"                                  | VERIFIED          | `doclinks.go:237-240`; `TestALinkUnderADeletedFileIsRefused`                                |
| 10  | "one into a submodule that is not checked out passes"                                                 | VERIFIED          | `doclinks.go:234-236`; `doclinks_test.go:217-233` (`absent`)                                |
| 11  | "Red first: CI 52330483814" (2.22)                                                                    | UNVERIFIABLE-HERE | The CI run would settle it                                                                  |
| 12  | "the two readings of the mode went red under planted faults (CI 52334251600, 52334316005)"            | UNVERIFIABLE-HERE | The CI runs would settle it. Plants `5cd9458e8` and `479b72f6c` exist and are reverted      |
| 13  | "indented code that opens a quote right after a paragraph ... is judged"                              | VERIFIED          | `markdown.go:95`: neither `blank` nor `indented` is set                                     |
| 14  | "or follows a heading that ends a list, is judged"                                                    | REFUTED           | See above                                                                                   |
| 15  | "a setext heading of several lines gives the last line's anchor"                                      | VERIFIED          | `markdown.go:161,178-182`: only the line above is kept                                      |
| 16  | "and one in a quote inside a list item gives none"                                                    | REFUTED           | See above                                                                                   |
| 17  | "a rule outside a list item under its continuation line gives an anchor, so a dead link to it passes" | VERIFIED          | `markdown.go:180-192`: a continuation line has indent 0                                     |
| 18  | "A CommonMark parser ... is a new dependency"                                                         | VERIFIED          | `qa/go.mod` has no goldmark. The root `go.mod:31`, another module, has it as indirect       |
