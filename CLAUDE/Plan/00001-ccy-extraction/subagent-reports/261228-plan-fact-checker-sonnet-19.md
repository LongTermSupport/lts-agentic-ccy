# Fact check: task 2.22

Scope: only the lines added to `PLAN.md` for task 2.22, checked against `qa/doclinks` and
`qa/cmd/qa-doc-links`. Checked by reading the files; no test or Go command was run.

## Refuted

### 1. "A link to a path under a tracked file that is deleted in the working tree passes"

True only when the deleted file is not a markdown file the stage judges (not markdown, or under
a skip).

- `Judge` reads every tracked markdown file that no skip covers (`qa/doclinks/doclinks.go:100-111`).
- The list comes from `git ls-files -z --cached` (`qa/cmd/qa-doc-links/main.go:82`), which still
  names a file deleted but not staged.
- `fs.ReadFile` fails on it (`doclinks.go:157-160`), and `Run` returns `ExitCannotRun`
  (`doclinks.go:255-257`). `TestRunPassesAndCannotRun` expects that exit for a tracked
  `gone.md` that is absent (`doclinks_test.go:241-244`).

So when the deleted file is a judged markdown file, the run does not pass: it ends without
judging the tree. What this changes: the red case of task 2.22 needs a deleted file that is not
markdown (or is under a skip), and the task's sentence should say so. A judged `.md` file would
fail for a different reason. The same unqualified wording is in task 2.19 (`PLAN.md:208-209`),
which the diff does not change.

## All claims

| No. | Claim                                                                              | Verdict                 | Evidence                                                                                                                                                                       |
| --- | ---------------------------------------------------------------------------------- | ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "A link to a path under a tracked file that is deleted in the working tree passes" | REFUTED (holds in part) | For other files `behind` returns true on `fs.ErrNotExist` (`doclinks.go:225-232`); for a judged markdown file the run cannot run (above).                                      |
| 2   | "(the limit under 2.19)"                                                           | VERIFIED                | Task 2.19 states it (`PLAN.md:207-209`); the code comment agrees (`doclinks.go:222-223`).                                                                                      |
| 3   | "a submodule that is not checked out still passes" (its present behaviour)         | VERIFIED                | Absent directory: `doclinks.go:230-231`. Directory present: `doclinks.go:237`. Cases `absent/y.md` and `sub/y.md`, neither expected as a finding (`doclinks_test.go:211-228`). |

"It should be refused, red first" is a requirement and was not judged.
