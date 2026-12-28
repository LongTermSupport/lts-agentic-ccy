# Fact check: what `restore --dry-run` writes to stdout (plan 00036)

Only what the latest diff adds or changes about the code today. Checked by reading
`internal/sessions/`; nothing was run. Paths below are in that folder.

7 claims: 4 verified, 3 refuted, 0 unverifiable.

## Refuted

**R1. The `would start` and `would not start` lines are "for seats that have no record"**
(design section 1).
One `would not start` line is for a seat that a record does start, under another team:
`would not start <words> in <dir>: the record <name> already starts this seat, under <seat@team>`
(`seatpass.go:129-135`).
Changes: say "for seats in the seat checkouts, including one a record starts under another team".

**R2. `seatPass` and `notStartedSeat` are named as where those lines come from** (section 1).
`would not start` is written by `notStartedSeat` (`seatpass.go:221-225`). `would start` is written
by `seat` (`seatpass.go:165-167`). `seatPass` (`seatpass.go:46-53`) starts the pass and writes
nothing to stdout.
Changes: cite `seat` and `notStartedSeat`.

**R3. "prints `would fail <name>: <why>` for each record"** (section 1).
The line is written only for a record that would fail (`restore.go:610-616`, `:651-655`, and
`:563-566` for an unreadable one). Records marked no-restore, opencode ones and running sessions
get none (`restore.go:623-649`).
Changes: add "that would fail".

## Every line a dry run can write to stdout

| Line                                                                                              | No NAME | With NAME | Written at            |
| ------------------------------------------------------------------------------------------------- | ------- | --------- | --------------------- |
| `would fail <file name>: record-unreadable`                                                       | yes     | yes       | `restore.go:563-565`  |
| `would fail <name>: <why>`                                                                        | yes     | yes       | `restore.go:650-654`  |
| `would start <words> in <dir>, resuming <what> (last ran <ago>)`                                  | yes     | no        | `seatpass.go:160-167` |
| `would not start <words> in <dir>: the record <name> already starts this seat, under <seat@team>` | yes     | no        | `seatpass.go:129-135` |
| `would not start <words> in <dir>: its conversation's transcript is gone; run ... to choose`      | yes     | no        | `seatpass.go:141-143` |
| `would not start <words> in <dir>: the restore starts ccy seats only; run ... with cc`            | yes     | no        | `seatpass.go:145-147` |
| `would not start <words> in <dir>: it is already started under <seat@team>, so ...`               | yes     | no        | `seatpass.go:152-154` |

- `<what>` is `its conversation`, or the conversation's prompt in double quotes
  (`seatpass.go:160-163`). Whether that prompt can hold a newline was not checked.
- `<why>` for a record is one of the words `planRestore` returns (`restore.go:178-208`, with
  `recordRefusal` for two of them). `start-failed` is not reached in a dry run
  (`restore.go:664-667`).
- With NAME the seat pass does not run (`restore.go:488-490`, `:570-572`).
- `--help` after the verb prints the usage text on stdout instead of running (`app.go:309-312`).
- Everything else the dry run says goes through `sayf` or `fail`, to stderr (`app.go:372`,
  `:520-524`), including `would close` for a dead pane (`deadpane.go:38`).
- Limit: the tmux adapter is given stdout (`app.go:375`), and it and the other packages the dry run
  calls were not opened. Within `internal/sessions/`, no other write to stdout is on this path.

The design's account of the kinds of line is complete: `would fail`, and with no NAME also
`would start` and `would not start`. Its description of them has the three faults above.

## Claims table

| No. | Claim (where)                                                         | Verdict  | Evidence                                        |
| --- | --------------------------------------------------------------------- | -------- | ----------------------------------------------- |
| 1   | stdout has `would fail <name>: <why>` "for each record" (design 1)    | REFUTED  | R3                                              |
| 2   | With no NAME, also `would start` and `would not start` (design 1)     | VERIFIED | `seatpass.go:166`, `:224`; `restore.go:570-572` |
| 3   | Those lines are "for seats that have no record" (design 1)            | REFUTED  | R1                                              |
| 4   | They are located at `seatPass` and `notStartedSeat` (design 1)        | REFUTED  | R2                                              |
| 5   | The help names only the `would fail` lines on stdout (design 1)       | VERIFIED | `usage.txt:140-152`                             |
| 6   | A dry run's stdout has `would start` and `would not start` (design 3) | VERIFIED | `seatpass.go:165-167`, `:221-225`               |
| 7   | The seat pass prints both, for the help to name (PLAN task 1.4)       | VERIFIED | `seatpass.go:166`, `:224`; `usage.txt:140-152`  |

Not checked, as they are not about what the code does: the statements in PLAN task 1.2.
