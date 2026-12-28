# Fact check: Task 1.3 row and two journal entries

Scope: the Task 1.3 row of `PLAN.md`, and the journal entries `183523Z-action-affc8a.md` and
`185202Z-action-106831.md` under `JOURNAL/2026-12-28/`. CI results were not checked.

24 claims: 18 verified, 0 refuted, 6 unverifiable.

## Refuted

None.

## Notes on verified claims

- Claim 5: the shutdown assertion runs on the shutdown package's fakes, not the restart package's.
  "The package's fakes" is exact only for the restart test; "with no real session" holds for both.
- Claim 16: true of the two help plants, because `errHas` stops at the summary line before the
  help is read. For the plant disabling the `cc` check it is stronger than the tree supports: the
  case "a ccy name recorded as cc is left running" does not depend on the summary wording, so it
  would have told the planted tree from the fixed one in that run.
- Outside the diff: `design.md` lines 144-145 still say no test settles what a teamchat restart
  does with a `cc` session. Task 1.3 now does.

## Claims

Paths are relative to the repository root.

| #   | Claim                                                                                                                                       | Verdict           | Evidence                                                                                                                                                                      |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "It did: it closed one and started it again."                                                                                               | VERIFIED          | Before `9870e249e`, `prepareV2` had no prefix check, so a `cc` record reached `actCycle`; `cycleAll` closes then calls `startAgain` (`internal/teams/restart/v2.go:123-150`). |
| 2   | "It now leaves it running" / "`v2.go` now leaves a session with a `cc` record running."                                                     | VERIFIED          | `internal/teams/restart/v2.go:90-93`; `v2cc_test.go:59-62`.                                                                                                                   |
| 3   | "and says how to resume it"                                                                                                                 | VERIFIED          | `v2.go:91-92`; `internal/teams/usage.txt:209-211`.                                                                                                                            |
| 4   | "the recommended default of the design"                                                                                                     | VERIFIED          | `design.md:140`: "It leaves it running and says so, as the v1 help says". The resume hint is not part of that row.                                                            |
| 5   | "Limits: all on the package's fakes, with no real session."                                                                                 | VERIFIED          | `v2cc_test.go:26-35,51-57`; `internal/teams/shutdown/v2found_test.go:37-53`. See note.                                                                                        |
| 6   | "That shutdown's finding hands over a `cc` session is shown by the session's name"                                                          | VERIFIED          | `v2found_test.go:38-52`: name `cc-v2host`, no record written in the test.                                                                                                     |
| 7   | "the restart decides by the record's prefix"                                                                                                | VERIFIED          | `v2.go:90`; cases at `v2cc_test.go:20-21`.                                                                                                                                    |
| 8   | "and closes nothing that has no record."                                                                                                    | VERIFIED          | `v2.go:82-87` marks it failed; `cycleAll` takes only pending jobs (`v2.go:128`); case at `v2cc_test.go:22`.                                                                   |
| 9   | "That the seat is resumable with `ccy-teams seats recent` after `/exit` rests on the help text, not on a run."                              | VERIFIED          | `usage.txt:352-358`; the restart test only matches the help's text (`v2cc_test.go:69-78`).                                                                                    |
| 10  | "the help's sentence that neither seat line makes the exit 1 rests on reading `restore.go` and `seatpass.go`"                               | VERIFIED          | Sentence at `internal/sessions/usage.txt:149-150`. Neither line adds a failure: `seatpass.go:165-167,221-228`.                                                                |
| 11  | "The test checks the line kinds, not that sentence."                                                                                        | VERIFIED          | `internal/sessions/restore_help_test.go:27-49`: exit 1 is asserted with a "would fail" record present.                                                                        |
| 12  | "An over-long line of that test is wrapped here."                                                                                           | VERIFIED          | `git log -p 10f857f96`: the `record(...)` call is split over four lines.                                                                                                      |
| 13  | "Task 1.3 done ... closed a running `cc` session and started it again (CI 52359718637)"                                                     | UNVERIFIABLE-HERE | The behaviour is claim 1; the run's result needs its CI log.                                                                                                                  |
| 14  | "The cases by record were red for a `cc` record under another name"                                                                         | VERIFIED          | `595e0e305` (the cases) precedes `9870e249e` (the check), so "a ccy name recorded as cc" wants 0 closes from code that closed it.                                             |
| 15  | The run 52360423007 gave that red result                                                                                                    | UNVERIFIABLE-HERE | Needs that CI log.                                                                                                                                                            |
| 16  | "The plants pushed with that wording proved nothing and were run again after `71d50c4ce` corrected it."                                     | VERIFIED          | `53f9f49e0` to `99dc6adb2` precede `71d50c4ce`; `8cbeb5ecb` to `23e0a0cfb` follow it. See note.                                                                               |
| 17  | "the test expected the summary 'left as they are' for one session, where restart says 'left as it is'"                                      | VERIFIED          | `git log -p 71d50c4ce`; `internal/teams/restart/restart.go:272-276`.                                                                                                          |
| 18  | "The first red had not reached that line."                                                                                                  | VERIFIED          | `errHas` calls `t.Fatalf` at the first missing string (`helpers_test.go:236-242`), and the `cc` sentence comes before the summary.                                            |
| 19  | The first run of the fix (52360461411) failed                                                                                               | UNVERIFIABLE-HERE | Needs that CI log. The cause given is claim 17.                                                                                                                               |
| 20  | "`71d50c4ce` passed (52361455180)."                                                                                                         | UNVERIFIABLE-HERE | Needs that CI log.                                                                                                                                                            |
| 21  | "Plants, each alone then reverted: the `cc` check disabled ..., the help without the way on ..., the help without the `seats recent` entry" | VERIFIED          | `8cbeb5ecb`/`b6beade7d`, `ca47d7b74`/`2ab3c01bc`, `3ba72dd59`/`23e0a0cfb`: one change each, each reverted before the next.                                                    |
| 22  | The three plant runs' results, including that the last "also failed the test that every verb answers help"                                  | UNVERIFIABLE-HERE | Needs CI logs 52361491251, 52361523864, 52361544576. The named test is `internal/teams/helpverbs_test.go:42`.                                                                 |
| 23  | "The reverted head `23e0a0cfb` passed (52361560557)"                                                                                        | UNVERIFIABLE-HERE | Needs that CI log.                                                                                                                                                            |
| 24  | "and has the corrected tree."                                                                                                               | VERIFIED          | `git diff --stat 71d50c4ce 23e0a0cfb` prints nothing.                                                                                                                         |
