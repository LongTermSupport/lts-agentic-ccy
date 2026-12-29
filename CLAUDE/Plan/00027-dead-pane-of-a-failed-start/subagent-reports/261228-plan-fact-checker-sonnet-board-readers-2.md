# Fact check: Plan 00027, Tasks 4.4.10 and 4.4.15

Scope: the claims added or changed by the diff to `PLAN.md`, checked against the working tree. No
Go command was run. Paths are under `internal/teams/`.

## Refuted

### R1 (claim 1): the reader list is not complete for restore reads

- The list counts `seats/seats.go:234`, a read of `SessionRestore[row.Record]`, as a reader.
- `picker/menu.go:124` reads the same map to word the restore line, and `board/v2holder.go:123`
  reads it for the RESTORE column. `picker/menu.go:297` reads `SeatRestore` likewise. None of the
  three is listed.
- What it changes: only the completeness of the list. All three word or show restore, and none
  reaches a session's agent.

## All claims

| No. | Claim                                                                                                                             | Verdict  | Evidence                                                                                                                                                                                                        |
| --- | --------------------------------------------------------------------------------------------------------------------------------- | -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "The readers of the board's session answers, under `internal/teams/`"                                                             | REFUTED  | R1.                                                                                                                                                                                                             |
| 2   | "Ask which are over, and act on no agent of one" (the five sites)                                                                 | VERIFIED | `board/snapshot.go:211`; `picker/addrunning.go:36`, `:57`, `:67`; `shutdown/shutdown.go:329-343`; `shutdown/v2host.go:199-205` (idle or unreached, never a job); `restart/jobs.go:178-179`, `:234-236`.         |
| 3   | "`board/collect.go:599` and `board/v2.go:149` show its name without `(stopped)`; `table.go:131`, `graph.go:146` print the column" | VERIFIED | `collect.go:599-600` and `v2.go:149` mark only a name that is not listed, and a held one is listed (`collect.go:307-309`); the other two print `r.Session`.                                                     |
| 4   | "Attach, which keeps every session: `picker/menu.go:314` and `:322`, `seats/seats.go:100` and `:109`"                             | VERIFIED | The four lines read `Live` alone.                                                                                                                                                                               |
| 5   | "`board/v2holder.go:108` makes a row a holder only for a held lock"                                                               | VERIFIED | `v2holder.go:106-109`: `HolderRuns` is set only for `KeeperRunning` and a listed name.                                                                                                                          |
| 6   | "`picker/menu.go:142` then offers attach (`picker/keys.go:73`) and remove (`keys.go:134`)"                                        | VERIFIED | `menu.go:123`, `:131-135`, `:142`, `:149-154`; `keys.go:70-73`, `:130-134`.                                                                                                                                     |
| 7   | "`shutdown/v2host.go:223` closes only holders whose lock is held (`:131`)"                                                        | VERIFIED | `v2host.go:94` passes `closeHolders` the `live` slice, filled at `:131-132`; `:223-239`.                                                                                                                        |
| 8   | "Each goes by the lock, whatever the panes say. A row with a free lock offers neither."                                           | VERIFIED | None of `v2holder.go:100-117`, `menu.go:141-146` or `closeHolders` reads `Over`. A free lock never sets `HolderRuns` (`v2holder.go:111-117`), so attach and remove are refused (`menu.go:142`).                 |
| 9   | "Record only: `seats/seats.go:234` turns restore on or off"                                                                       | VERIFIED | `seats.go:234`, `:240`, `:254` (`SetRestore`).                                                                                                                                                                  |
| 10  | "Add: `picker/addrunning.go:280` picks `row.Record`, offered only when it runs (`:36`)"                                           | VERIFIED | `addrunning.go:36-37`, `:279-286`.                                                                                                                                                                              |
| 11  | "Wind-down, which keeps every session: `winddown/winddown.go:366`"                                                                | VERIFIED | `winddown.go:366-377`; the reason is at `:323-325`.                                                                                                                                                             |
| 12  | "`board/snapshot.go:292` `addDesired` gives a seat to a listed session's membership, over or not"                                 | VERIFIED | `snapshot.go:292-298` tests `Live` only. The memberships are first narrowed to those `discover.Current` keeps (`collect.go:409`).                                                                               |
| 13  | "a held session's leftover membership takes its seat over another session's record (`discover/discover.go:89`)"                   | VERIFIED | `discover.go:89-103`. It holds when that membership is the first one read for the seat (`:96`) and the name's record carries the bus (`:171-176`). Whether a held pane occurs with such a leftover was not run. |
| 14  | "so the readers above can see the held name where a running session also holds the seat"                                          | VERIFIED | `discover.go:102`, `snapshot.go:305`, `collect.go:592`, `:607` (`Record` is that name).                                                                                                                         |
