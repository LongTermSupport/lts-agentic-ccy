# Fact check: Tasks 2.3 and 2.5 of PLAN.md

Scope: only the claims the diff adds or changes. 10 claims: 9 verified, 0 refuted, 1 unverifiable.

## Claims

| No. | Claim                                                                                               | Verdict           | Evidence                                                                                                                                                                                                          |
| --- | --------------------------------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Task 2.3 done: "the input form, the refusal text, the usage text and the documentation" (0677773ef) | VERIFIED          | `git show --stat aeb7e465b` (an earlier commit on the way to 0677773ef) changes `seatsession.go`, `seatconversation.go`, `elsewhere.go`, `usage.txt` and `docs/ccy.md`; 0677773ef finishes `seatconversation.go`. |
| 2   | "manual full run 52508527341 green"                                                                 | VERIFIED          | `gh run view`: `workflow_dispatch`, head 0677773efc6d, conclusion success.                                                                                                                                        |
| 3   | "rows for the refusals and reports the coverage floor found unrun"                                  | VERIFIED          | Run 52516544426 (c0c8046a3) failed on both runners: statement coverage 89.2% below 90. f0dcb962e then added rows for refusals and reports.                                                                        |
| 4   | "proven by plant, not red first"                                                                    | VERIFIED          | The push runs of f0dcb962e, which added the rows, succeeded; the only red of these rows is the plant run.                                                                                                         |
| 5   | "rows head 0b81408a029c green with coverage, run 52522634438"                                       | VERIFIED          | Head 0b81408a029c, conclusion success; the log of both go-qa jobs says `coverage: passed` (a diff-mode run).                                                                                                      |
| 6   | "plants run 52523786947"                                                                            | VERIFIED          | Head 471adde5c ("plant, to prove the new rows"), conclusion failure.                                                                                                                                              |
| 7   | "the 11 rows red and no other"                                                                      | VERIFIED          | Both runners show the same 11 `--- FAIL` lines: 3 `TestStartPlan...` and 8 `TestSeatsBySessionName...`. These are the 11 test functions added between 0677773ef and 0b81408a0.                                    |
| 8   | "reverted tree-equal"                                                                               | VERIFIED          | `git rev-parse` gives tree 29dc28bd7653 for both 0b81408a0 and a57096465.                                                                                                                                         |
| 9   | "The plants were committed before the reviewer had read the base run; read afterwards"              | UNVERIFIABLE-HERE | Nothing in the plan folder records when the reviewer read the run. The reviewer's dated message would settle it. The times allow it: the base run ended 12:46:47Z and the plant commit is 12:47:12Z.              |
| 10  | "base green"                                                                                        | VERIFIED          | Run 52522634438 and the second push run of 0b81408a0 (52522634440) both succeeded.                                                                                                                                |

## Refuted claims

None.

## Note outside the claims

The manual full run of claim 2 is on 0677773ef. Later commits on the branch change `usage.txt`,
`docs/ccy.md`, one comment line of `seatconversation.go` and test files, so that run does not cover
the current head. The plan does not say it does.
