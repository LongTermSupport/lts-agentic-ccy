# Fact check: Plan 00027, the Task 4.4.10 reader list

Scope: the claims added by the diff to `PLAN.md`, checked against the working tree. No Go command
was run. Paths are under `internal/teams/`.

## Refuted

### R1 (claim 5): "the row keeps the name so it can be attached" does not hold at `board/v2.go:149`

- `addSeatsOnlyRows` (`board/v2.go:152-155`) sets `Record` and `V2: true`, and never
  `HolderRuns`. `addV2Rows` returns straight after it (`board/v2.go:163-165`), so `showHolder`
  does not run for these rows.
- A v2 session row with a `Record` gets `v2SeatActions` (`picker/menu.go:111-112`). Its attach
  line is refused whenever `!row.HolderRuns` (`picker/menu.go:142`, `:149-151`), and so is the
  action itself (`picker/keys.go:69-72`).
- So a row from `v2.go:149` keeps the name but cannot be attached from the board, whether its
  session is held or running. The reason is right for `board/collect.go:599` only.
- What it changes: the reason given for `v2.go:149`. Related, in `board/v2holder.go:111-114`: a
  listed session whose lock is not held is shown `(ended)` or `(not confirmed)` with no
  `Record`, so such a row offers no attach either. This bears on the task's headline "one
  holding only a failed start can be attached" for v2 rows.

### R2 (claim 2): the list is not every reader of the board's session answers

Every read of the `Live` and `Over` maps is listed. These reads of a row's `Session` or `Record`
are not:

| Site                                       | What it does                                               | Does it reach a held session's agent?                       |
| ------------------------------------------ | ---------------------------------------------------------- | ----------------------------------------------------------- |
| `picker/keys.go:73`                        | attaches `row.Record`                                      | attach only; gated by `v2RemoveRefusal`                     |
| `picker/keys.go:134`                       | runs `remove row.Record`                                   | gated by `v2RemoveRefusal` (`keys.go:130`)                  |
| `picker/addrunning.go:280`                 | picks the session named `row.Record` and adds it to a team | offered only when `r.live(row.Record)` (`addrunning.go:36`) |
| `seats/seats.go:234-240`                   | turns restore on or off for `row.Record`                   | changes the record, not an agent                            |
| `board/table.go:131`, `board/graph.go:146` | display `Session`                                          | no, display only                                            |

What it changes: the word "Every". No omitted site was found that acts on the agent of a held
session without one of the listed checks.

## All claims

| No. | Claim                                                                                                                                              | Verdict           | Evidence                                                                                                                                                                                                                                                                                         |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "The start offer (`picker/offers.go`, through `board.HoldsLiveSeat`) counts no held session as holding a seat."                                    | VERIFIED          | `picker/offers.go:397`; `board/snapshot.go:211` excludes `s.Over`; `Over` is filled at `board/collect.go:308-309`.                                                                                                                                                                               |
| 2   | "Every reader of the board's session answers, under `internal/teams/`"                                                                             | REFUTED           | R2.                                                                                                                                                                                                                                                                                              |
| 3   | "`board/snapshot.go:206` `HoldsLiveSeat`: asks which are over."                                                                                    | VERIFIED          | `board/snapshot.go:206-211`.                                                                                                                                                                                                                                                                     |
| 4   | "`board/collect.go:599`, `board/v2.go:149`: the `(stopped)` mark of the SESSION column, which acts on nothing"                                     | VERIFIED          | `collect.go:599-600` and `v2.go:149-150` only append the word. Neither reads `Over`, so a held session shows no mark.                                                                                                                                                                            |
| 5   | "the row keeps the name so it can be attached"                                                                                                     | REFUTED           | R1: true of `collect.go:607`, false of `v2.go:153`.                                                                                                                                                                                                                                              |
| 6   | "`board/v2holder.go:100`, `picker/menu.go:142`, `shutdown/v2host.go:223`: treat the session as a holder only while its keeper holds the seat lock" | VERIFIED          | `v2holder.go:108-109` sets `HolderRuns` only for `KeeperRunning` and a listed name; `menu.go:142` requires `HolderRuns`; `v2host.go:94`, `:131-132` pass `closeHolders` only `KeeperRunning` holdings.                                                                                           |
| 7   | "which a session with no agent does not [hold]"                                                                                                    | UNVERIFIABLE-HERE | The probe is a `flock` test (`seat/lockprobe.go:111` in the teamchat module, v0.1.72). That no process of a held pane keeps the lock depends on the launched process tree. A test holding a real lock through a failed start, then probing it, would settle it.                                  |
| 8   | "`board/snapshot.go:292` `addDesired`: places the seat under the name; the readers of the row judge it."                                           | VERIFIED          | `snapshot.go:292-298` filters on `Live` only. Note: a desired membership takes the seat over another session's record (`discover/discover.go:96-102`), so a held session's leftover membership would hide that other session from the readers. Whether that state can arise was not established. |
| 9   | "`picker/menu.go:314` and `:322`, `seats/seats.go:100` and `:109`: attach, which keeps every session."                                             | VERIFIED          | The four lines read `Live` alone, for attaching.                                                                                                                                                                                                                                                 |
| 10  | "`picker/addrunning.go:65`, `shutdown/shutdown.go:328`, `shutdown/v2host.go:199`, `restart/jobs.go:178`: ask which are over."                      | VERIFIED          | `addrunning.go:67`; `shutdown.go:329`; `v2host.go:200`; `jobs.go:179` passes `held[j.name]`.                                                                                                                                                                                                     |
| 11  | "`winddown/winddown.go:366`: team wind-down, which keeps every session."                                                                           | VERIFIED          | `winddown.go:366-377`, with the reason at `:323-325`.                                                                                                                                                                                                                                            |
