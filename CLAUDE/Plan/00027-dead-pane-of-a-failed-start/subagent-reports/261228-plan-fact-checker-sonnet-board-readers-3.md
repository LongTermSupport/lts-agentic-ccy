# Fact check: board-readers.md and the plan text pointing at it

27 claims: 22 verified, 4 refuted, 1 unverifiable. Paths are under `internal/teams/` unless said.

## Refuted

1. **Claim 5, "not added to a team, not taken over" (`picker/addrunning.go:67`).** A held
   session is taken over. `restoredBy` (`addrunning.go:56-60`) returns the record's session when
   `r.live` is false, and `addToSeat` (`:160`, `:196`) then offers the take-over, which turns that
   session's restore off (`:213`). `picker/held_test.go:55-62`
   (`TestAHeldSessionWhoseRecordRestoresItsSeatIsTakenOver`) pins this. The row should say it is
   not added to a team, and its restoring record is taken over like a stopped session's.
2. **Claim 1, "Every reader ... is in board-readers.md".** `picker/addrunning.go:57`
   (`restoredBy`) asks `r.live(row.Record)` and reads `SeatRestore`; it is not listed. The file
   names only `:36` and `:280` as going through `:67`.
3. **Claim 10, `board/collect.go:599`, `session += "(stopped)"`.** Those words are on line 600.
   Line 599 is the condition, `} else if _, live := s.Live[record]; !live {`.
4. **Claim 11, `board/v2.go:149`, `session += "(stopped)"`.** Those words are on line 150.
   Line 149 is the condition.

## All claims

| No. | Claim                                                                                           | Verdict           | Evidence                                                                                                                                                                    |
| --- | ----------------------------------------------------------------------------------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | PLAN: "Every reader of the board's session answers ... is in board-readers.md"                  | REFUTED           | `picker/addrunning.go:57` absent                                                                                                                                            |
| 2   | PLAN: "`addDesired` is Task 4.4.15"                                                             | VERIFIED          | `PLAN.md:144`; `board/snapshot.go:292-298`                                                                                                                                  |
| 3   | "A held session ... is still in `Snapshot.Live`; `Snapshot.Over` names it"                      | VERIFIED          | `board/collect.go:307-309`                                                                                                                                                  |
| 4   | `board/snapshot.go:211` `live && !s.Over[session]`; holds no seat                               | VERIFIED          | line 211; `picker/offers.go:397`                                                                                                                                            |
| 5   | `picker/addrunning.go:67`; "not added to a team, not taken over"                                | REFUTED           | line and words correct; `addrunning.go:56-60`, `:196`; `held_test.go:55-62`                                                                                                 |
| 6   | `shutdown/shutdown.go:329`; no agent of it is shut down                                         | VERIFIED          | lines 328-343 make no job. This is the `planFor` path; the lock path is claims 18 and 21                                                                                    |
| 7   | `shutdown/v2host.go:200`; ended seat counts as idle                                             | VERIFIED          | lines 200-202                                                                                                                                                               |
| 8   | `restart/jobs.go:179`; prepared as held                                                         | VERIFIED          | line 179; `restart.go:189-194`; `jobs.go:234`                                                                                                                               |
| 9   | `addrunning.go:36` and `:280` go through `:67`                                                  | VERIFIED          | line 36 gates the action; line 280 picks by name                                                                                                                            |
| 10  | `board/collect.go:599`, `session += "(stopped)"`                                                | REFUTED           | words on line 600                                                                                                                                                           |
| 11  | `board/v2.go:149`, `session += "(stopped)"`                                                     | REFUTED           | words on line 150                                                                                                                                                           |
| 12  | `board/table.go:131` prints `r.Session`                                                         | VERIFIED          | line 131                                                                                                                                                                    |
| 13  | `board/graph.go:146` `"session "+r.Session`                                                     | VERIFIED          | line 146                                                                                                                                                                    |
| 14  | `picker/menu.go:314`; attach offered                                                            | VERIFIED          | lines 314-317                                                                                                                                                               |
| 15  | `picker/menu.go:322`; attach offered                                                            | VERIFIED          | lines 322-329 (refused if open elsewhere)                                                                                                                                   |
| 16  | `seats/seats.go:100`; attaches                                                                  | VERIFIED          | line 100                                                                                                                                                                    |
| 17  | `seats/seats.go:109`; attaches                                                                  | VERIFIED          | line 109                                                                                                                                                                    |
| 18  | `board/v2holder.go:108`; holder only if its lock is held                                        | VERIFIED          | lines 108-110                                                                                                                                                               |
| 19  | `board/v2holder.go:111`; shown `(ended)`, no `Record`                                           | VERIFIED          | lines 111-112; `v2.go:277-280` sets none                                                                                                                                    |
| 20  | `picker/menu.go:142`; attach and remove only for a held lock                                    | VERIFIED          | lines 141-154                                                                                                                                                               |
| 21  | `shutdown/v2host.go:131` collects what `:223` can close                                         | VERIFIED          | lines 131-135, 223-242                                                                                                                                                      |
| 22  | `picker/keys.go:73` and `:134` act behind `:142`'s refusal                                      | VERIFIED          | `keys.go:70`, `:130` call `v2RemoveRefusal`                                                                                                                                 |
| 23  | "Whether a held session can still hold a seat lock is not shown by any line in this repository" | UNVERIFIABLE-HERE | a pattern search outside this plan and completed plans found no such line, which does not prove there is none; a real-lock test with a held pane would settle the behaviour |
| 24  | `seats/seats.go:234`, `menu.go:124`, `:297`, `v2holder.go:123` use the restore flag             | VERIFIED          | each line reads `SessionRestore` or `SeatRestore`                                                                                                                           |
| 25  | `winddown/winddown.go:366`; taken as a job                                                      | VERIFIED          | lines 366-377                                                                                                                                                               |
| 26  | `winddown/windstep.go:190`; a dead or ended pane fails it by name                               | VERIFIED          | `windstep.go:188-190`; `internal/restore/verdict.go:139-143`                                                                                                                |
| 27  | `board/snapshot.go:292` `addDesired` filters on `Live` alone                                    | VERIFIED          | function at 292, filter at 293                                                                                                                                              |
