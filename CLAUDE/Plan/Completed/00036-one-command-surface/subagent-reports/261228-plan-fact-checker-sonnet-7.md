# Fact check: closing diff of Plan 00036

Scope: only the claims the closing diff adds or changes. Read from the current tree and `git log`.
No Go, `gh` or `ccy` command was run.

## Refuted

### 11. "`design.md` sentences that tasks 1.3 and 1.4 made out of date are corrected."

One such sentence is left. `design.md` section 5, step 3, still says "Read the list before saying
yes: see the `cc` question in section 6." Task 1.3 answered that question: a `cc` session is left
running (`internal/teams/restart/v2.go:90-93`), and the row in section 6 now says "built by task
1.3".

A related, weaker case is in section 2: `restart`, for a running session, "does what the ... restart
and `retoken` do today: close it and start it again". The restart it names no longer does that for
a `cc` session. As a proposal it may stand if the exception is meant to be decided at build time.

Effect on the plan: correct step 3 (and qualify section 2) before the closing commit, since the
entry says `design.md` is not edited afterwards, or narrow the journal sentence.

## All claims

| No. | Claim (quoted)                                                                                                                                                   | Verdict           | Evidence                                                                                                                                          |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "Complete (delivered in da2a5b328, b815d5170 and 541ca81f3)"                                                                                                     | VERIFIED          | `git log`: all three exist and are on the first-parent line ending at `origin/main` = `541ca81f3`                                                 |
| 2   | "A reviewed design with a recommended default for each open question." (checked)                                                                                 | VERIFIED          | `design.md:137-143`: five questions, each with a default; review recorded in `PLAN.md` task 1.2. The reviewer's independence rests on that record |
| 3   | "the review read help texts and a few lines of code, not behaviour"                                                                                              | UNVERIFIABLE-HERE | Agrees with `PLAN.md` task 1.2; what was read would need the review's own record                                                                  |
| 4   | "the surface itself is not built"                                                                                                                                | VERIFIED          | `internal/sessions/usage.txt` lists no `status`, `stop`, `stand-down` or `restart NAME` verb                                                      |
| 5   | "a `cc` session excepted, which is left running (Plan task 1.3)"                                                                                                 | VERIFIED          | `internal/teams/restart/v2.go:90-93`; `v2cc_test.go:46-67`; `restart.go:8,118`                                                                    |
| 6   | "Its help names all three kinds of line (Plan task 1.4)."                                                                                                        | VERIFIED          | `internal/sessions/usage.txt:141-150`: `would fail`, `would start`, `would not start`                                                             |
| 7   | "It leaves it running and says so: built by task 1.3"                                                                                                            | VERIFIED          | `v2.go:88-94`; `git diff --stat b815d5170 541ca81f3` shows `v2.go` changed                                                                        |
| 8   | "nothing was run against a real session"                                                                                                                         | UNVERIFIABLE-HERE | Agrees with `PLAN.md` task 1.3; no file can show that nothing was run                                                                             |
| 9   | "Task 1.3 settled by test, on fakes, that a ... restart closed a `cc` session; it now leaves one running."                                                       | VERIFIED          | `v2cc_test.go:46-62` asserts nothing closed or started, on fakes; `541ca81f3` added the `cc` check to `v2.go`                                     |
| 10  | "its four tasks are done and the success criterion is met with the limits written beside it"                                                                     | VERIFIED          | `PLAN.md:28-53`: tasks 1.1 to 1.4 and the criterion are checked, limits beside it                                                                 |
| 11  | "`design.md` sentences that tasks 1.3 and 1.4 made out of date are corrected."                                                                                   | REFUTED           | `design.md:125-126`; see above                                                                                                                    |
| 12  | "`design.md`: HISTORICAL ... it moves with this folder"                                                                                                          | VERIFIED          | The diff renames it into `Completed/`; `git ls-files` lists it there                                                                              |
| 13  | "Landed: the design `da2a5b328`, task 1.4 `b815d5170`, task 1.3 `541ca81f3`."                                                                                    | VERIFIED          | `git diff --stat` per landing: design and plan files; `usage.txt` and its test; `v2.go` and `v2cc_test.go`                                        |
| 14  | "Branches of the last landing ... removed through the daemon as merged."                                                                                         | UNVERIFIABLE-HERE | Neither branch is a local or `origin` tracking ref; how it was removed needs the removal record, and the remote itself was not asked              |
| 15  | "Building the surface is not started and needs a plan of its own."                                                                                               | VERIFIED          | No such verb in `usage.txt`; no plan in the index builds this surface                                                                             |
| 16  | Index row 00036: "a reviewed design ..., not built, with the restore dry run help and the ... restart of a `cc` session corrected (issue 280), delivered in ..." | VERIFIED          | As claims 1, 4, 5 and 6                                                                                                                           |
| 17  | Row 00007 now in `Completed/README.md`, link `00007-rootless-engine-assert/PLAN.md`                                                                              | VERIFIED          | `git ls-files` finds the target; the row is gone from `Plan/README.md`                                                                            |
| 18  | "Total 50, Active 16, Completed 33, Cancelled 1"                                                                                                                 | VERIFIED          | 16 active rows; 30 completed rows in the index plus 3 in the archive; 1 cancelled; 16+33+1 = 50; 00036 is no longer listed as active              |
