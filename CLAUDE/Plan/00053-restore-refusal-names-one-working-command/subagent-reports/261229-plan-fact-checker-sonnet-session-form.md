# Plan 00053: fact check of the session-name form

Scope: claims about existing code that the diff adds or changes in PLAN.md and ROWS.md. Nothing
was run; the verdicts are from reading the tree.

## Refuted

1. "With a seat record that names the record's seats: the command by team, as before." (ROWS.md,
   "The text the refusal prints")

   The command by team is not always accepted in that condition. `conversation.SeatsOfTeams`
   (`internal/conversation/seatrecord.go`, `recordedSeatOf`) refuses a team that has more than one
   seat record in the checkout, whichever seats the session record names. So a checkout with a
   record for the named seat and one for a second seat of the same team gets a refused command,
   against the first goal of the plan.

   What it changes: name the command by team only when `SeatsOfTeams(checkout, teams)` succeeds
   and equals the record's list, and use `--session` otherwise. E5 needs a twin with two seat
   records of one team. `elsewhereError` today names the team form unconditionally.

## All claims

| No  | Claim                                                                                         | Verdict           | Evidence                                                                                                                                         |
| --- | --------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "For a teamed session with no seat record the command it names is refused"                    | VERIFIED          | `elsewhere.go` names the team form; `recordedSeatOf` refuses a team with no record                                                               |
| 2   | "Choice A printed the session record's seat list ... `project_seat_number_text` refuses that" | VERIFIED          | `qa/rules/testdata/src/fix/internal/teams/badseattext/bad.go:57`                                                                                 |
| 3   | "CI run 52501729506 is its red"                                                               | UNVERIFIABLE-HERE | the CI run log                                                                                                                                   |
| 4   | "The rows already red, which the reviewer passed (R1 to R8 ...)"                              | UNVERIFIABLE-HERE | the tests exist in `internal/teams/restorerefusal_test.go`; the CI run and the reviewer's verdict would settle the rest                          |
| 5   | The seats form is run in the session's checkout                                               | VERIFIED          | `seatconversation.go`: `Getwd` is used as the checkout                                                                                           |
| 6   | `--session` can read the record, take its list and do what the list form does                 | VERIFIED          | `registry.Locate` and `Store.Get`, `discover.RecordTeams`, then the existing `SeatsOfTeams` and `set`; a list naming every seat passes unchanged |
| 7   | "with a seat record it names the team" as an accepted command (first bullet of the text)      | REFUTED           | see above                                                                                                                                        |
| 8   | "A list naming a seat the checkout's pool does not hold is set as the seats form sets it"     | VERIFIED          | `set`, `RepairLauncher` and `RecordSeatsOf` never read the pool                                                                                  |
| 9   | "The analyzer is a row of its own: red at fd37ae228"                                          | UNVERIFIABLE-HERE | a go-qa run on that commit                                                                                                                       |
| 10  | "while the analyzer fails, CI starts no test"                                                 | UNVERIFIABLE-HERE | the stage order of the pinned go-qa-ci reusable workflow                                                                                         |
| 11  | "The refused text change ... is reverted"                                                     | VERIFIED          | `elsewhere.go` holds the earlier team-form text                                                                                                  |
| 12  | `--resume <id> --rebind` is ccy only                                                          | VERIFIED          | no `rebind` in `internal/ccclaude`                                                                                                               |
