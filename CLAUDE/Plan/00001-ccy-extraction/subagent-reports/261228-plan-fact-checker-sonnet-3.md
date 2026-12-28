# Fact check: Plan 00001, the added text on the first `doc-links` run and task 2.8

Only the claims the change adds to `PLAN.md` (lines 201 to 211) are checked. Read from the tree,
`git log`, `git grep`, and the Go module cache copy of go-qa-ci v0.14.0, the version `qa/go.mod`
pins. No Go command was run.

## Refuted claims

None.

## Finding that changes task 2.8

The tree already answers the question task 2.8 leaves open: at the pinned go-qa-ci version, a
docs-only push does not run `doc-links`.

- The reusable go-qa workflow, in `docs-only` mode, appends
  `-t record -t suppression -t summary -t docs -t ci` to the command
  (`.github/workflows/reusable-go-qa.yml`, near line 314, in go-qa-ci).
- When any `-t` name is given, only the named tools and stages are selected, plus the record check
  (`internal/tools/tools.go:62-100` in go-qa-ci). Project stages are added only when no name is
  given. `doc-links` is a project stage (`qa/go-qa.toml:186-197`) and is not named.
- What this changes: the second sentence of the acceptance ("making it run is the next unit")
  is the expected path, not a contingency. The planted docs-only push would pass, not fail red.
- Outside the checked text: the comment at `qa/go-qa.toml:185`, "No `when`, so that a change to
  documentation alone runs it too", is contradicted by the same two files.
- Limit: `.github/workflows/ci.yml` pins the workflow by commit sha, and its header says that is
  the same commit as the `qa/go.mod` version. That equality was not checked.

## Claims

| #   | Claim                                                                 | Verdict           | Evidence                                                                                                                                          |
| --- | --------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "First run, the stage alone: red on two anchors"                      | UNVERIFIABLE-HERE | A run result; the CI run's log would settle it                                                                                                    |
| 2   | "74 relative links in 22 files"                                       | VERIFIED          | At `0dd1b4eb8`: 22 tracked markdown files outside the three skips; `git grep` finds 74 relative inline targets and no reference definition        |
| 3   | The two anchors were in `docs/ccy.md` and `docs/ccy-changelog.md`     | VERIFIED          | The removed lines of `d74f5abfe` hold both targets as quoted                                                                                      |
| 4   | "Both are URLs now"                                                   | VERIFIED          | `docs/ccy.md:1642`, `docs/ccy-changelog.md:4818`                                                                                                  |
| 5   | "the stage judges 72 relative links"                                  | VERIFIED          | The same count at `HEAD` gives 72 targets in 22 files                                                                                             |
| 6   | "A heading in the test's own fixture linked a file [it] did not hold" | VERIFIED          | `f88e7ef7d` changes `(x.md)` to `(b.md)` at `qa/doclinks/doclinks_test.go:35`                                                                     |
| 7   | "the stage's rule, run by the tests, caught it"                       | UNVERIFIABLE-HERE | The mechanism holds: the fixture is judged as `docs/b.md` (`doclinks_test.go:55-61`), adding a second finding. A test run's log would show it did |
| 8   | "Proved on a branch that carries `qa/`"                               | UNVERIFIABLE-HERE | The branch does change `qa/` (`git diff --stat origin/main...HEAD -- qa`); the proof itself is a CI run result                                    |
| 9   | "the docs-only push is task 2.8, open"                                | VERIFIED          | `PLAN.md:207`                                                                                                                                     |
| 10  | A docs-only push running `doc-links` is "Not yet shown"               | VERIFIED          | No run of one is recorded in the plan; see the finding above, which says it will not run                                                          |
| 11  | "CI measures a `ci/` branch from its merge base with `main`"          | VERIFIED          | `.github/workflows/ci.yml:103-104`; go-qa-ci's scope step diffs `origin/main...HEAD` for a non-default branch                                     |
| 12  | "so it needs a branch off `main` once the stage is there"             | VERIFIED          | This branch changes `qa/`, which gives a full run; `origin/main` (`8530780e1`) does not yet hold the stage                                        |

12 claims: 9 verified, 0 refuted, 3 unverifiable.
