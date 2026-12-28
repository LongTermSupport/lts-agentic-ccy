# Fact check: rows 2.19 to 2.21 of PLAN.md

Scope: the claims the diff adds in task rows 2.19, 2.20 and 2.21. Checked against the tree and
git log by reading. No Go command was run.

## Refuted

### Claim 6: "The cases never red before (...)" is not the whole set

At least two cases added after the second reading passed on the code they were added against,
are not in the row's list, and have no plant among the ten.

- `"an HTML link is not judged"` (`qa/doclinks/doclinks_test.go:94`) was added in `e2919f64b`,
  a commit that changes no code for it. Row 2.17 says itself that it "records behaviour the
  stage already had".
- `"a file with a colon, written as a path"` (`qa/doclinks/doclinks_test.go:97`) was added in
  `ae4845b12`. The scheme pattern there, `^(?:[A-Za-z][A-Za-z0-9+.-]*:|//)`, does not match
  `./notes:v2.md`, and the fixture tracks `docs/notes:v2.md`, so the case passed at once. It is
  the guard of 2.10.

What it changes: row 2.21 either plants a fault for these two cases too, or narrows its sentence
to name the cases it did plant.

## All claims

| #   | Claim                                                                                                                    | Verdict           | Evidence                                                                                                                                                                        |
| --- | ------------------------------------------------------------------------------------------------------------------------ | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "A submodule whose directory is absent ended the run"                                                                    | VERIFIED          | Before `237edbb84`, `behind` returned any `fs.Lstat` error, and `Run` exits `ExitCannotRun` on an error from `Judge` (`doclinks.go:255-257`)                                    |
| 2   | "a link into it passes"                                                                                                  | VERIFIED          | `qa/doclinks/doclinks.go:229-231`; case `[e](absent/y.md)` at `doclinks_test.go:212,220,225`                                                                                    |
| 3   | "Red first: CI 52298160215, both architectures."                                                                         | UNVERIFIABLE-HERE | The CI run record would settle it. In the tree, fixture `f8efcc0bd` precedes the fix `237edbb84`                                                                                |
| 4   | "A URL of a scheme other than those of 2.10 (`magnet:`) is refused"                                                      | VERIFIED          | `urlTarget` omits it (`doclinks.go:36`), `scheme` catches it (`doclinks.go:193-194`)                                                                                            |
| 5   | "with its case and its sentence in `CLAUDE/QA.md`"                                                                       | VERIFIED          | `doclinks_test.go:56`; `CLAUDE/QA.md:51-53`; both added in `237edbb84`                                                                                                          |
| 6   | "The cases never red before (2.13's `<a name>`, 2.15, 2.16, 2.20 and the guards of the indented and quoted code blocks)" | REFUTED           | See above                                                                                                                                                                       |
| 7   | "each went red under a planted fault, on both architectures, on its own test"                                            | UNVERIFIABLE-HERE | The CI logs would settle it. By reading, the ten plants each target a listed case: `<a name>` (1), indented guards (2, 3), quoted guard (4), 2.15 (5), 2.16 (6 to 9), 2.20 (10) |
| 8   | "each plant is reverted to the same tree"                                                                                | VERIFIED          | `git log --format='%h %p %T %s'`: all ten reverts, and `e8c031157`, have tree `8496cb846`, the tree of `237edbb84`, parent of plant 1                                           |
| 9   | "(CI 52298252882, ... 52298652677; the head after them green, 52298672106)"                                              | UNVERIFIABLE-HERE | The CI run records would settle it. Ten run numbers are listed for ten plants                                                                                                   |
