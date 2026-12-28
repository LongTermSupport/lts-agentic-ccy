# Fact check: Plan 00001, the `doc-links` text of task 2.7

Scope: the lines of `PLAN.md` added under task 2.7, judged against `qa/doclinks`,
`qa/cmd/qa-doc-links` and `qa/go-qa.toml` by reading them. Nothing was run.

## Refuted

**2. "a relative link to a file or directory that is not tracked" is refused.**
This holds for inline links, images and reference definitions only. `linksOf`
(`qa/doclinks/markdown.go:112-121`) applies `inlineLink` and `referenceLink` and nothing else, so
a relative HTML link (`<a href="gone.md">`, `<img src="gone.png">`) is not judged, and the plan's
"Not judged" list does not name it. A `git grep` for `<a` or `<img` with `href=` or `src=` in
tracked markdown outside the three skipped directories found none, so no present link escapes.

Change to the plan: add "HTML `href` and `src` links" to the "Not judged" list, or say the stage
judges markdown-syntax links.

## All claims

| #   | Claim                                                                                                                     | Verdict              | Evidence                                                                                                                                                                       |
| --- | ------------------------------------------------------------------------------------------------------------------------- | -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "The check: the `doc-links` stage (`qa/doclinks`)"                                                                        | VERIFIED             | `qa/go-qa.toml:186-197` runs `./cmd/qa-doc-links`, which calls `doclinks.Run` (`main.go:70`)                                                                                   |
| 2   | "It newly refuses, in tracked markdown, a relative link to a file or directory that is not tracked"                       | REFUTED (HTML links) | Markdown syntax is refused (`doclinks.go:161-162`, files from `git ls-files`); HTML links are not read (`markdown.go:112-121`). No other stage in `qa/go-qa.toml` checks links |
| 3   | "and a `#anchor` with no such heading in a markdown target"                                                               | VERIFIED             | `doclinks.go:164-172`; anchors come from ATX and setext headings only (`markdown.go:68-76`); test cases in `doclinks_test.go:45-48`                                            |
| 4   | "Not judged: links written under `CLAUDE/Plan/`, `.claude/` and `CLAUDE/core/` (each a named `-skip` in `qa/go-qa.toml`)" | VERIFIED             | `qa/go-qa.toml:194-196`; the skip tests the linking file (`doclinks.go:79-82`), so links into those directories are judged                                                     |
| 5   | Not judged: "URLs with a scheme"                                                                                          | VERIFIED             | `doclinks.go:31,101-103`; the pattern also passes `//host` URLs                                                                                                                |
| 6   | Not judged: "anchors into files that are not markdown"                                                                    | VERIFIED             | `doclinks.go:164`: an anchor is judged only for a tracked file whose extension is `.md`                                                                                        |
