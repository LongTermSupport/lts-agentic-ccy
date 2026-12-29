# Plan 00053 fact check: the changed choices and rows in ROWS.md

Scope: the claims the diff adds or changes about existing code. The diff changes ROWS.md only.
Everything is from reading the code; nothing was run.

## Refuted claims

### "A covers both launchers" (it does not cover a host `cc` record below its checkout's top)

A host `cc` session may run in a directory below the top of its checkout
(`internal/conversation/seats.go`, `ForSeatsIn`). For such a record:

- `--set` looks for the transcript in the folder of the directory given as the checkout, which for
  `cc` is taken as the top (`internal/conversation/seatrecord.go`, `TranscriptOf`, reached from
  `RepairLauncher`). A conversation run below the top has its transcript elsewhere, so it is
  refused.
- A seat record written by `--set` names the top (`RecordSeatsOf`), and a restore refuses a `cc`
  seat record whose directory is not the session record's (`fromSeatRecords`,
  `rec.Dir != dir`).

What it changes: A covers ccy records, and `cc` records that ran in the checkout's top. R3 needs a
`cc` record below the top, where the refusal must name no command that would be refused, or A or B
must be changed to cover it (B does not: `cc` has no `--rebind`).

## Claims

| #   | Quoted claim                                                                                         | Verdict           | Evidence                                                                                                                                                             |
| --- | ---------------------------------------------------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "Today the refusal gives that command the team names alone"                                          | VERIFIED          | `internal/conversation/elsewhere.go`, `elsewhereError`: `membership.Teams(list)`                                                                                     |
| 2   | "which are looked up in the seat records, and there are none"                                        | VERIFIED, limited | `seatrecord.go`, `SeatsOfTeams`, `recordedSeatOf`. True with no seat record of the team (the R1 state). A record of another seat of the team would be picked instead |
| 3   | "A list that names its seats is taken as given"                                                      | VERIFIED          | `SeatsOfTeams` keeps any item holding `@`                                                                                                                            |
| 4   | "A covers both launchers"                                                                            | REFUTED           | above                                                                                                                                                                |
| 5   | "only a session record whose list names every seat"                                                  | VERIFIED          | `parseList` refuses a team alone in `--set` with no record to resolve it                                                                                             |
| 6   | "B covers seated ccy launches only: a host `cc` launch has no `--rebind`"                            | VERIFIED          | `--rebind` is read in `internal/teams/seatresume.go`; nothing in `internal/teams/teamchatlaunch` reads it                                                            |
| 7   | "With a team named alone, the launch picks the seat, which need not be the one the restore looks up" | VERIFIED          | `start.go`, `bySeats` uses the session record's own list; the launch chooses its own                                                                                 |
| 8   | "D ... leaves no record to restore"                                                                  | VERIFIED          | `internal/sessions/forget.go` removes the session record                                                                                                             |
| 9   | S2 "today the command does not look"                                                                 | VERIFIED          | `internal/conversation/retire.go` renames without looking for a transcript                                                                                           |
| 10  | A's "the refusal's text only, if row R1 passes" and R1's outcome                                     | UNVERIFIABLE-HERE | Row R1 settles it                                                                                                                                                    |
| 11  | "the reviewer asked that a conversation recorded nowhere else stays refused"                         | UNVERIFIABLE-HERE | The reviewer's verdict; not a claim about the code                                                                                                                   |
