# Plan 00001 fact check: the `qa/go.sum` note of task 2.8

Scope: only the two lines the diff adds to `PLAN.md` under task 2.8, checked with `git grep`,
`git log` and reading. No Go command was run.

5 claims: 1 verified, 0 refuted, 4 unverifiable.

| #   | Quoted claim                                          | Verdict           | Evidence                                                                                           |
| --- | ----------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------- |
| 1   | "The `qa/go.sum` lines of v0.16.0"                    | VERIFIED          | `qa/go.sum:1-2` are the two go-qa-ci v0.16.0 lines; `qa/go.mod:11` requires that version.          |
| 2   | "were written by a local `go` run"                    | UNVERIFIABLE-HERE | The tree does not record what wrote a line. The record of the run that wrote them would settle it. |
| 3   | "against the project's rule"                          | UNVERIFIABLE-HERE | No tracked rule found that such a run breaks; see below. The rule's own text would settle it.      |
| 4   | "they stand because they match the checksum database" | UNVERIFIABLE-HERE | A lookup of v0.16.0 in the public checksum database would settle it.                               |
| 5   | "and CI is green on them"                             | UNVERIFIABLE-HERE | The CI result for a commit that holds these lines would settle it.                                 |

## Refuted claims

None.

## Claim 3

`git grep` over the tracked files for wording that forbids or restricts a local `go` run, or the
writing of `go.sum` by one, found no rule. The tracked rules ask for the opposite: `CLAUDE.md:45`
requires `go -C qa tool go-qa --root .. run --no-fix` before each commit, and `README.md:81` gives
the same command. A reader of the plan therefore cannot find the rule it names. The plan can name
the rule and where it is stated, or drop the clause.
