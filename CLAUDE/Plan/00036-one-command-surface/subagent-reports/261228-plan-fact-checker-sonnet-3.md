# Fact check: the latest design and PLAN.md changes (plan 00036)

Only what the latest diff adds or changes about the code today, plus the statements in task 1.2.
Checked by reading the named files; nothing was run. `sessions/` and `teams/` are under
`internal/`.

10 claims: 7 verified, 1 refuted, 2 unverifiable.

## Refuted

**R1. "On stdout it prints only the `would fail` lines, as its help says"** (section 1,
"`restore --dry-run`").
A dry run with no NAMEs also prints on stdout `would start <seat> in <dir>, resuming ...`
(`sessions/seatpass.go:165-167`) and `would not start ...` (`sessions/seatpass.go:221-225`),
for seats that have no session record. `restoreAll` runs that pass in a dry run
(`sessions/restore.go:570-572`), as does the empty-registry branch (`:488-490`).
The help says stdout gets one line for each record that would fail
(`sessions/usage.txt:141-144`); it does not say nothing else is printed there.
Changes: say stdout has the `would fail` lines for records and, with no NAMEs, the seat pass's
`would start` and `would not start` lines. Section 3 is affected too: a table put on stderr
"in place of its prose", with stdout unchanged, leaves those seat lines outside the table.
The journal's finding F2 (`JOURNAL/2026-12-28/174407Z-finding-9971ea.md`) says the same as the
refuted sentence. Task 1.1's "corrected against the code" holds except for this sentence.

## Claims table

| No. | Claim (where)                                                                        | Verdict           | Evidence                                                                                             |
| --- | ------------------------------------------------------------------------------------ | ----------------- | ---------------------------------------------------------------------------------------------------- |
| 1   | A review of `92bd3377a` and `b85e5afaf` had its findings taken (PLAN 1.2)            | VERIFIED          | both commits exist; `JOURNAL/2026-12-28/174407Z-finding-9971ea.md`, `174509Z-decision-82b851.md`     |
| 2   | Its reader did not write the draft (PLAN 1.2)                                        | UNVERIFIABLE-HERE | the journal says "independent"; a record naming the reader would settle it                           |
| 3   | It read the help texts and a few lines of code, not behaviour (PLAN 1.2)             | UNVERIFIABLE-HERE | the journal says "against the help texts"; no review report was found naming what was read           |
| 4   | `seats recent` restarts a seat no session holds (section 1 table)                    | VERIFIED          | `teams/usage.txt:350-356`; `teams/seatrecent.go:165-168`                                             |
| 5   | `ccy-teams restore` is refused for every team, in `dispatch` (1)                     | VERIFIED          | `teams/app.go:446`, `:484-485`, `:835-838`                                                           |
| 6   | Its help says refused for a v1 team and still describes restoring a backup (1)       | VERIFIED          | `teams/usage.txt:171-174`                                                                            |
| 7   | Team `wind-down` commits, stops, compacts the large ones; `Summary`, in its help (1) | VERIFIED          | `teams/winddown/winddown.go:148-155`                                                                 |
| 8   | `restore --dry-run` prints on stderr a line for every record it judges (1)           | VERIFIED          | `sessions/restore.go:401-411`, `:636-642`, `:650-666`, `:795-802`; `sessions/app.go:372`, `:521-524` |
| 9   | On stdout it prints only the `would fail` lines, as its help says (1)                | REFUTED           | R1                                                                                                   |
| 10  | The "left running and says so" promise for `cc` is in the v1 help (section 6)        | VERIFIED          | `teams/restart/restart.go:118`, above the v2 paragraph at `:125-130`; v1 is refused at `:185-187`    |
