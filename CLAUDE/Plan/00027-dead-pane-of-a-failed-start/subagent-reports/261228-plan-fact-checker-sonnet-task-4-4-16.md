# Plan 00027: fact check of the task 4.4.16 wording

Scope: only the claims the diff to `PLAN.md` adds or changes. No test or go command was run.

6 claims: 4 verified, 1 refuted, 1 unverifiable.

## Refuted

**Claim 2: "any non-zero status takes the one branch of `lib/session-registry.bash`".**
Status 88 is non-zero and takes its own branch, with its own wording, and exits before the other
(`files/var/local/claude-yolo/lib/session-registry.bash:605`; the comment at lines 586-589 says
so; `CCY_EXIT_UNATTENDED_STOP=88` at `lib/unattended-stop.bash:14`).

What it changes: the sentence should read "any non-zero status but 88 (the unattended stop)". For
every other status, a claude ending in error is worded like a failed start, so the task needs no
other change.

## All claims

| #   | Claim                                                                                                      | Verdict           | Evidence                                                                                                                                                                                                                                                                              |
| --- | ---------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "the wrapper marks and words the pane of a claude that ran and ended in error like a failed start's"       | VERIFIED          | `session-registry.bash:605`: the trampoline sees only the launcher's exit status, so both cases get the same `@ccy-ended` mark and "exited with status" line (status 88 aside, claim 2). The Go trampoline (`internal/registry/restore.go:623-637`) also does not tell the two apart. |
| 2   | "any non-zero status takes the one branch of `lib/session-registry.bash`"                                  | REFUTED           | See above.                                                                                                                                                                                                                                                                            |
| 3   | "the verdict goes by the last line (`restore.Judge`)"                                                      | VERIFIED          | `internal/restore/verdict.go:138-143`. A not-started outcome and a session that is not live are decided first (lines 132-137).                                                                                                                                                        |
| 4   | "`TestAHeldPaneWithClaudesScreenAboveReadsAsEnded` holds it with claude's drawn input box above that line" | VERIFIED          | `internal/restore/verdict_test.go:70-83`: the fixture is `screentest.Ready` then the ended line, asserted to read as ended for both prefixes.                                                                                                                                         |
| 5   | "red under a plant in run `52256358734`"                                                                   | UNVERIFIABLE-HERE | The plant is commit `69a38e335`, and journal entry `083427Z-action-7bfcf6.md` records the run. The run's own result would settle it; it was not read.                                                                                                                                 |
| 6   | "No behaviour changed"                                                                                     | VERIFIED          | `git log --stat 0ae581e2c~1..HEAD`: the only code changes beside the test are the two plants and their removals. `git diff --stat` over the same range lists no non-test source file.                                                                                                 |
