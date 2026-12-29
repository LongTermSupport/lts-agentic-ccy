# Plan 00053 fact check: ROWS.md and the changed part of PLAN.md

Scope: the claims the diff adds or changes, and what ROWS.md says existing commands do. Proposed
rows and tests were not judged as facts. Everything is from reading the code; nothing was run.

## Refuted claims

None. Claims 2 and 3 hold only with the limits given in "What the rows leave out".

## Claims

| #   | Quoted claim                                                                                  | Verdict               | Evidence                                                                                                                                                                                                                                                                                      |
| --- | --------------------------------------------------------------------------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | PLAN: "its refusal stays, and only the command it names changes"                              | Intention, not judged | A non-goal. The second choice also changes what a command accepts, which ROWS.md and Task 1.2 say.                                                                                                                                                                                            |
| 2   | "the launch's existing repair, `--resume <id> --rebind`"                                      | VERIFIED, limited     | `internal/conversation/seatrecord.go:405-409` (`WaysOn` names `<launcher> --teams ... --resume <id> --rebind`); `internal/teams/seatresume.go:228-253` handles it. Seated ccy launches only: `files/var/local/claude-yolo/claude-yolo`, `ccy_seats_resume` runs only when `TEAMS_GIVEN=true`. |
| 3   | "its command already exists, needs no seat name from the person"                              | VERIFIED, limited     | A team named alone goes to `ccy-teams choose-teams`, which takes the seat this checkout worked in and refuses a real choice (`claude-yolo`, `ccy_launch_teams`, the comment naming R90).                                                                                                      |
| 4   | R1/R3 premise: the command needs no seat record                                               | VERIFIED (by reading) | `seatresume.go:233-253`: a `SeatError` from `ForSeatsOf` falls through to `record(..., id, source)`. So with no seat record the id is recorded with or without `--rebind`.                                                                                                                    |
| 5   | "and keeps the session record"; R1 "the next restore starts the session"                      | UNVERIFIABLE-HERE     | Row R1 settles it: run the launch, then the restore, over the made-up state, and compare the session record before and after.                                                                                                                                                                 |
| 6   | "`retire-conversation` moves the conversation record aside, beside itself"                    | VERIFIED              | `internal/conversation/retire.go:76` renames it to `conversation.retired.json` in the same directory.                                                                                                                                                                                         |
| 7   | "it touches no transcript and no session record"                                              | VERIFIED              | `retire.go:26-80` opens only the checkout and renames that one file. `internal/sessions/retire.go:39-53` only reads the session records.                                                                                                                                                      |
| 8   | "`retire-conversation` accepts the session's own name ... a refused state" (is refused today) | VERIFIED              | `internal/sessions/retire.go:48-53` refuses any name that has a session record.                                                                                                                                                                                                               |
| 9   | "Name `forget`, saying it removes the session record: the refusal's text only"                | VERIFIED              | `internal/sessions/forget.go` already removes the record; nothing in the command need change.                                                                                                                                                                                                 |
| 10  | "The third choice cannot meet the plan's first goal, since it leaves no record"               | VERIFIED              | As claim 9: a restore has no record of that name to start.                                                                                                                                                                                                                                    |

## What the rows leave out

These are not refutations of a written sentence. They bear on the choice.

1. **The command needs `--teams <team>`.** Without it the launcher never runs seat-resume, and
   `--rebind` is left among claude's arguments. The choices table writes only
   `--resume <id> --rebind`.
2. **A cc record has no `--rebind`.** Nothing in `internal/teams/teamchatlaunch` reads it
   (`ccrun.go:402` strips only `--fresh`); `internal/registry/restore.go:204` drops it for ccy
   only. The first choice does not cover a seated host cc record.
3. **The seat picked may not be the record's.** A restore looks up the seats in the record's own
   `--teams` list (`internal/conversation/start.go`, `bySeats`). With no seat record, a team
   named alone could record a different seat. R1 should run with the team alone, as a person
   would type it, against a record holding a numbered seat.
4. **In R1's state `--rebind` does nothing** (claim 4). It matters only when the seats record
   another conversation.
5. **The command the refusal names today for a teamed record looks broken with no seat record.**
   `internal/conversation/elsewhere.go` names `ccy-teams seats conversation <teams> --set <id>`,
   then the restore. `internal/teams/seatconversation.go` calls `SeatsOfTeams` before `--set`,
   which refuses a team with no seat record here (`seatrecord.go`, `recordedSeatOf`, "no seat of
   team ... has a conversation recorded"). The test
   `TestStartPlanRefusesARenamedTeamchatSessionAndResumesItOnceItsSeatsAreSet` checks the text,
   then writes the seat record with `RecordSeatsOf` directly, so it never runs the command.
   Repairing that command is a further choice the table does not list.
6. **S2 would be new behaviour.** `Retire` today renames a regular file without reading it or
   looking for its transcript.
