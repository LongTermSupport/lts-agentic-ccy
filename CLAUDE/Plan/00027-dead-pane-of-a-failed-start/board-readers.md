# Readers of the board's session answers, beside a held session (Task 4.4.10)

A held session (every pane over) is still in `Snapshot.Live`; `Snapshot.Over` names it. Paths are
under `internal/teams/`, lines as the code stands.

## Changed

| Line                    | Words                      | With a held session             |
| ----------------------- | -------------------------- | ------------------------------- |
| `board/snapshot.go:211` | `live && !s.Over[session]` | it holds no seat; start offered |

## Asks which are over (unchanged)

| Line                       | Words                                        | With a held session           |
| -------------------------- | -------------------------------------------- | ----------------------------- |
| `picker/addrunning.go:67`  | `return ok && !r.snap.Over[name]`            | not added to a team           |
| `shutdown/shutdown.go:329` | `live = live && !over[row.Record]`           | no agent of it is shut down   |
| `shutdown/v2host.go:200`   | `KeeperEnded && (!named \|\| over[session])` | its ended seat counts as idle |
| `restart/jobs.go:179`      | `r.prepare(j, team, live, held[j.name])`     | prepared as held              |

`picker/addrunning.go:36`, `:57` and `:280` go through `:67`. At `:36` it gates the action that
then picks the session (`:280`). At `:57` (`restoredBy`) a held session whose record restores into
the seat counts as not running, so it is taken over like a stopped one and its restore turned off
(`picker/held_test.go`, `TestAHeldSessionWhoseRecordRestoresItsSeatIsTakenOver`).

## Display (unchanged): nothing is acted on

| Line                   | Words                                    | With a held session     |
| ---------------------- | ---------------------------------------- | ----------------------- |
| `board/collect.go:606` | `session += "(stopped)"` when not listed | name shown without mark |
| `board/v2.go:150`      | `session += "(stopped)"` when not listed | name shown without mark |
| `board/table.go:131`   | prints `r.Session`                       | prints the name         |
| `board/graph.go:146`   | `"session "+r.Session`                   | prints the name         |

## Attach (unchanged): a held session is there to be attached

| Line                 | Words                                           | With a held session |
| -------------------- | ----------------------------------------------- | ------------------- |
| `picker/menu.go:314` | `if _, live := r.snap.Live[row.Session]; !live` | attach offered      |
| `picker/menu.go:322` | `clients, live := r.snap.Live[session]`         | attach offered      |
| `seats/seats.go:100` | `if _, live := snap.Live[row.Session]; !live`   | attaches            |
| `seats/seats.go:109` | `clients, live := snap.Live[session]`           | attaches            |

## Goes by the seat lock (unchanged)

| Line                     | Words                                                       | With a held session                    |
| ------------------------ | ----------------------------------------------------------- | -------------------------------------- |
| `board/v2holder.go:108`  | `case h.keeper == seat.KeeperRunning:` sets `HolderRuns`    | holder only if its lock is held        |
| `board/v2holder.go:111`  | `case live && h.keeper == seat.KeeperEnded:`                | shown `(ended)`, no `Record`           |
| `picker/menu.go:142`     | `!live \|\| !row.HolderRuns` refuses                        | attach and remove only for a held lock |
| `shutdown/v2host.go:131` | `if k == seat.KeeperRunning` collects what `:223` can close | closed only if its lock is held        |

`picker/keys.go:73` (attach) and `:134` (remove) act behind `:142`'s refusal. Whether a held
session can still hold a seat lock is not shown by any line in this repository; these readers go
by the lock, whatever the panes say.

## Record only (unchanged): no agent is involved

`seats/seats.go:234` picks the session record whose restore flag is turned on or off;
`picker/menu.go:124` and `:297` and `board/v2holder.go:123` read that flag.

## Wind-down (unchanged)

| Line                       | Words                                           | With a held session                   |
| -------------------------- | ----------------------------------------------- | ------------------------------------- |
| `winddown/winddown.go:366` | `_, live := snap.Live[row.Record]`              | taken as a job                        |
| `winddown/windstep.go:190` | `"claude is not running in it (...)"`, `j.fail` | a dead or ended pane fails it by name |

## Desired membership

`board/snapshot.go:293` `addDesired` takes no seat from a held session's membership. Where two
records name one seat the last one read keeps it, so `board/collect.go` `collectSessions` reads
held sessions' records first: a held session keeps only the seats no other record names.
