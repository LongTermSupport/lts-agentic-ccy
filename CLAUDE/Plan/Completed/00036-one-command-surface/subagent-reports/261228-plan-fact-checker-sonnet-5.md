# Plan 00036: fact check of the task 1.4 completion

Scope: the claims added or changed in `PLAN.md` (the task 1.4 row) and in the journal entry
`JOURNAL/2026-12-28/181256Z-action-f6d756.md`.

Paths below are under `internal/sessions/`.

## Refuted

None.

## Claims

| #   | Claim                                                                                                                        | Verdict                 | Evidence                                                                                                                                                                              |
| --- | ---------------------------------------------------------------------------------------------------------------------------- | ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | The help names every line a restore dry run prints on stdout, `would start` and `would not start` included                   | VERIFIED                | The restore path's stdout writes are `restore.go:613` and `seatpass.go:166,224`; `usage.txt:144-148` names all three. `sayf` writes to the terminal's error stream (`app.go:372,521`) |
| 2   | "red first"                                                                                                                  | VERIFIED (commit order) | `6790bc566` and `ccb434d76` (test) precede `30036f886` (help). The red run itself is claim 6                                                                                          |
| 3   | The test runs a dry run that prints all three kinds and requires the help to name each kind printed                          | VERIFIED                | `restore_help_test.go:24-45`                                                                                                                                                          |
| 4   | A kind no run of its fixture prints is not covered                                                                           | VERIFIED                | `restore_help_test.go:42` loops over the printed kinds only                                                                                                                           |
| 5   | `30036f886` is the help fix                                                                                                  | VERIFIED                | It adds the two lines to `usage.txt`                                                                                                                                                  |
| 6   | The test failed in CI 52354007339 on the two unnamed lines                                                                   | UNVERIFIABLE-HERE       | The CI run log                                                                                                                                                                        |
| 7   | The help fix passed in 52354536617                                                                                           | UNVERIFIABLE-HERE       | The CI run record                                                                                                                                                                     |
| 8   | Three planted faults, each reverted: help without `would start`, without `would not start`, and a dry run line of a new kind | VERIFIED                | `765d2b4f4`/`1ebd228a2`, `a46a45f8c`/`1c4ca450f`, `182a5c4d1`/`d6ba2337c`; the diffs match each description                                                                           |
| 9   | Each was pushed alone                                                                                                        | UNVERIFIABLE-HERE       | The push or CI records; the tree shows separate commits only                                                                                                                          |
| 10  | Runs 52354592972, 52354624917 and 52354658602 each failed on that test with that line named                                  | UNVERIFIABLE-HERE       | The CI run logs. The code agrees: each planted kind has no quoted form left in `usage.txt`                                                                                            |
| 11  | The reverted head `d6ba2337c` has the fix's tree                                                                             | VERIFIED                | `git rev-parse` gives `ec4d50db4589...` for the tree of both `d6ba2337c` and `30036f886`                                                                                              |
| 12  | `d6ba2337c` passed (52354673759)                                                                                             | UNVERIFIABLE-HERE       | The CI run record                                                                                                                                                                     |
| 13  | `ccb434d76` replaced a first form that only searched the help text with one that reads the lines a dry run prints            | VERIFIED                | The diff of `restore_help_test.go` in `ccb434d76` against `6790bc566`                                                                                                                 |

13 claims: 8 verified, 0 refuted, 5 unverifiable.
