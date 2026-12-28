# Fact check: PLAN.md tasks 2.18, 2.19 and 2.22

Scope: the claims the diff adds or changes. Checked against the current `qa/doclinks` and
`qa/cmd/qa-doc-links`, by reading only; no code was run, so each counterexample below is a trace
of `qa/doclinks/markdown.go` and wants a test case to confirm it. What a reader sees is judged by
the CommonMark block rules, which no file here can check.

## Refuted claims

Most consequential first.

### 4. A rule outside the list item still gives an anchor

```text
- item

  Title
---

[a](#title)
```

`Title` is in the list item and the rule is outside it, so it is no heading. `paragraphOn` records
an indent only for a line that carries the list marker (`markdown.go:178-181`). A continuation
line gets indent 0, so the rule at column 0 passes `underlinedBy` (`markdown.go:186-192`).

Changes: task 2.18 lets a dead anchor pass. The two cases for the rule cover only text on the
quote or marker line. The task needs this case, red first, or the limit stated.

### 1. Indented code in a quote is still judged right after a paragraph

```text
text
>     [a](gone.md)
```

The quote opens with a code block. The last line was neither blank nor indented code, so
`indentedCode` does not take it for code (`markdown.go:95`) and the link is judged.

Changes: part of what 2.18 set out to pass is still refused. The case in the tests has a `>` blank
line before the code.

### 2. Indented code after a heading is still judged when the heading ends a list

```text
- item
# Head
    [a](gone.md)
```

The heading ends the list, but `inList` is cleared only by an unindented line after a blank one
(`markdown.go:100-101`). The heading sets `code.blank` (`markdown.go:158`), which the `!b.inList`
test overrides. `CLAUDE/QA.md` states the limit for code inside a list; this code is outside it.

Changes: "right after a heading passes" needs this case fixed or named as a limit.

### 3. Some setext headings in a quote or list item give no anchor, or the wrong one

```text
> Foo
> bar
> ---
```

Only the line above the rule is kept (`markdown.go:161`), so the anchor is `#bar`, not one made
from the whole heading `Foo bar`. A quote inside a list item (`- > Title`, then `  > ---`) gives
no anchor: the text left after the list marker starts with `>` (`markdown.go:199`).

Changes: the claim holds for a one-line heading in a quote or a list item, not in both at once.

## Claims

Line numbers: `markdown.go` and `doclinks.go` are in `qa/doclinks`, `main.go` in
`qa/cmd/qa-doc-links`.

| #   | Quoted claim                                                                                               | Verdict           | Evidence                                                                                                                                                                                                                                     |
| --- | ---------------------------------------------------------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | 2.18: "A link in an indented code block inside a quote ... passes"                                         | REFUTED           | See above. It does pass after a blank quoted line (`markdown.go:74-77`).                                                                                                                                                                     |
| 2   | 2.18: "or right after a heading passes"                                                                    | REFUTED           | See above. It does pass outside a list (`markdown.go:158`).                                                                                                                                                                                  |
| 3   | 2.18: "an underlined (setext) heading in a quote or list item gives its anchor"                            | REFUTED           | See above. It does for a one-line heading in one of the two.                                                                                                                                                                                 |
| 4   | 2.18: "a rule outside that quote or item gives none"                                                       | REFUTED           | See above. It does for a quote, and for text on the list marker's line (`markdown.go:188-189`).                                                                                                                                              |
| 5   | 2.18: "Red first: CI 52330483814, both architectures"                                                      | UNVERIFIABLE-HERE | The CI run record would settle it. The cases (`bda0e02f6`) precede the change (`1bb6519ce`).                                                                                                                                                 |
| 6   | 2.18: "the rule's two cases went red under planted faults (CI 52334137497, 52334195957)"                   | UNVERIFIABLE-HERE | The CI run record would settle it. Plants `b379fd628` and `302c65c37` each break one condition of `underlinedBy`; `git diff --stat d36c183f0 HEAD -- qa` is empty.                                                                           |
| 7   | 2.22: "A submodule is told by its index mode"                                                              | VERIFIED          | `ls-files --stage` and the `160000` prefix (`main.go:74-107`); `behind` reads that set (`doclinks.go:234`).                                                                                                                                  |
| 8   | 2.22: "a link under a tracked file deleted in the working tree is refused"                                 | VERIFIED          | `behind` returns false on `fs.ErrNotExist` (`doclinks.go:237-240`). If the deleted file is a judged markdown file, the run ends as cannot run (`doclinks.go:115-117`, `163-166`) with no finding for the link; the old text of 2.19 said so. |
| 9   | 2.22: "(the limit of 2.19)"                                                                                | VERIFIED          | The diff shows 2.19 stated that limit. This change removes it there, so the reference now points at text 2.19 no longer holds.                                                                                                               |
| 10  | 2.22: "one into a submodule that is not checked out passes"                                                | VERIFIED          | `behind` returns true before any stat (`doclinks.go:234-236`); case `[e](absent/y.md)` (`doclinks_test.go:218`, `227`).                                                                                                                      |
| 11  | 2.22: "Red first: CI 52330483814"                                                                          | UNVERIFIABLE-HERE | The CI run record would settle it. `TestALinkUnderADeletedFileIsRefused` is added in `bda0e02f6`.                                                                                                                                            |
| 12  | 2.22: "the two readings of the mode went red under planted faults (CI 52334251600, 52334316005)"           | UNVERIFIABLE-HERE | The CI run record would settle it. Plants `5cd9458e8` (set not read) and `479b72f6c` (no entry listed) are reverted in the tree.                                                                                                             |
| 13  | 2.19: "A submodule whose directory is absent ended the run; a link into it passes", with the limit removed | VERIFIED          | As row 10; the limit no longer holds, as row 8.                                                                                                                                                                                              |
