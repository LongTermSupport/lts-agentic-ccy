# Fact check: the corrected design and PLAN.md (plan 00036)

Only the statements about today's code that the correcting diff adds or changes. Checked by reading
the current tree; nothing was run, so each verdict rests on code and help text. `sessions/`,
`teams/` and `registry/` mean those folders under `internal/`; `launcher` means
`files/var/local/claude-yolo/claude-yolo`; `lib/` is beside it.

31 claims: 28 verified, 3 refuted, 0 unverifiable.

## Refuted, most consequential first

**R1. "one session is restarted only as a side effect of `retoken`"** (section 1, "Team or seat").
The token failover also closes one running session and starts it again
(`internal/tokenfailover/act.go:721-779`); `restore` enables it (`sessions/restore.go:474-476`).
`ccy --max-age` also restarts one session on a fresh container (`launcher:290-294`).
Changes: the sentence, and the "Restart a running one" row. A new `restart` verb is not the only
path besides `retoken` that must agree on how a session comes back.

**R2. "the Go record writer (`registry.Store.Write`) refuses what a restore would refuse"**
(section 4). `Write` applies field checks and `ReplayRefusal` only
(`registry/registry.go:155-172`, `:199-209`). A restore also refuses a directory that is not a
checkout, a `--token` that is no token's name and a refused seat list
(`sessions/recordcheck.go:16-30`), among others (`sessions/restore.go:178-207`).
Changes: say "refuses the arguments a restore would not replay". The open question about the bash
writer already says "replay refusal", which is accurate.

**R3. `ccy-teams remove` listed as a way to stop** (section 1 table, "Stop").
It ends no session. On an agent-bus team the running sessions are taken off the team and "keep
running" (`teams/ops/takedown.go:221-261`). On a teamchat team it edits the declaration
(`teams/v2wizard/remove.go:26-62`); neither file calls the session closer or types `/exit`.
Changes: drop `remove` from the row.

## Claims table

| No. | Claim (where)                                                                 | Verdict  | Evidence                                                                                                     |
| --- | ----------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------ |
| 1   | Statements about today's commands corrected against the code (PLAN 1.1)       | VERIFIED | `JOURNAL/2026-12-28/173808Z-finding-0e83c8.md`; `git log`: `1556b1fef`                                       |
| 2   | The review taken in `2dc3ae5dd` has no recorded author (PLAN 1.2)             | VERIFIED | its message names no reviewer and the commit adds no report; the commit itself does carry a git author       |
| 3   | Start: `ccy --teams`, either picker, `declare` then `restore NAME` (1)        | VERIFIED | `sessions/usage.txt:10-11`, `:128-139`, `:240-267`; `teams/usage.txt:42`                                     |
| 4   | Restart stopped: `restore [NAME]`, `seats recent`, plain `ccy --teams` (1)    | VERIFIED | `teams/usage.txt:350-356`; `launcher:916-919`                                                                |
| 5   | Restart running: team `restart`, `retoken`, `restart-vm` (1)                  | VERIFIED | `teams/restart/v2.go:31-50`; `sessions/retoken.go:199-220`; `sessions/usage.txt:85-127`; incomplete, see R1  |
| 6   | Boot units run three verbs; post-boot verifies only after `restart-vm` (1)    | VERIFIED | `internal/bootunits/units.go:49`, `:65`, `:76-77`; `sessions/restartvm.go:191-200`                           |
| 7   | Switch token: `retoken`, `record-token`, `failover`, `ccy --token` (1)        | VERIFIED | `sessions/usage.txt:268-293`, `:363-378`                                                                     |
| 8   | See: `-l`, `token-report`, overview, `--graph`, `session list` (1)            | VERIFIED | `sessions/usage.txt:40`, `:410`; `teams/usage.txt:95-103`, `:536`                                            |
| 9   | Stop: `ccy --stop`, `--retire`, picker, `end-stopped`, `shutdown`, `remove`   | REFUTED  | R3 (`remove` only; the others: `launcher:300-301`, `sessions/usage.txt:7-10`, `:312`, `teams/usage.txt:175`) |
| 10  | Sources: the two usage files and the launcher's help (1)                      | VERIFIED | those files hold the help                                                                                    |
| 11  | Team restart: live sessions closed and restarted; others named and left (1)   | VERIFIED | `teams/restart/v2.go:52-74`, `:128-142`                                                                      |
| 12  | Its help opens with the agent-bus behaviour, refused today (1)                | VERIFIED | `teams/restart/restart.go:112-123`, `:185-188`; `teams/app.go:218`                                           |
| 13  | `ccy-teams restore` always refused; help still describes a restore (1)        | VERIFIED | `teams/app.go:484-485`; `teams/usage.txt:171-174`                                                            |
| 14  | `ccy-sessions restore` starts sessions (1)                                    | VERIFIED | `sessions/usage.txt:128-132`                                                                                 |
| 15  | Team `wind-down` commits, stops, compacts the large sessions (1)              | VERIFIED | `teams/winddown/winddown.go:148-151`; `sessions/usage.txt:53-73`                                             |
| 16  | A restart is for a team; one session only through `retoken` (1)               | REFUTED  | R1                                                                                                           |
| 17  | `restore --dry-run` prints a line for every record (1)                        | VERIFIED | `sessions/restore.go:401-411`, `:631-666`, `:795-802`                                                        |
| 18  | Team restart and `retoken` close and start again, resuming (2)                | VERIFIED | `teams/restart/v2.go:115-171`; `sessions/retoken.go:199-220`; see note 1                                     |
| 19  | Starting a team's stopped sessions would be new (2)                           | VERIFIED | `teams/restart/v2.go:70-72`                                                                                  |
| 20  | The boot unit runs `restore` with no name (2)                                 | VERIFIED | `internal/bootunits/units.go:49`                                                                             |
| 21  | The replayed command line is not printed by a restore (3)                     | VERIFIED | `sessions/restore.go:804-823`; `sessions/seatpass.go:160-169`                                                |
| 22  | `--check` prints `<name> RESTORABLE` or `<name> UNRESTORABLE <why>` (3)       | VERIFIED | `sessions/restore.go:377`, `:387`                                                                            |
| 23  | The launcher replaces a bare `--teams` before entering tmux (4)               | VERIFIED | `launcher:902-929`, `:1208-1219`                                                                             |
| 24  | The Go writer refuses what a restore would refuse (4)                         | REFUTED  | R2                                                                                                           |
| 25  | Bash `ccy_registry_write` writes and rewrites records without the refusal (4) | VERIFIED | `lib/tmux-session.bash:417`; `lib/session-registry.bash:265-324`, `:401`, `:463`, `:489`; see note 2         |
| 26  | `PutRaw` does not judge (4)                                                   | VERIFIED | `registry/restore.go:736-741`                                                                                |
| 27  | `--check` judges nothing with the unit off; skips two kinds (4)               | VERIFIED | `sessions/restore.go:334-342`, `:401-411`                                                                    |
| 28  | Team restart lists what it will do and asks (5)                               | VERIFIED | `teams/restart/v2.go:39-46`                                                                                  |
| 29  | `restore NAME`, then `set-going NAME`; no-restore is skipped (5)              | VERIFIED | `sessions/restore.go:401-405`, `:584-603`; see note 3                                                        |
| 30  | The help promises a running `cc` session is left running (6)                  | VERIFIED | `teams/restart/restart.go:118`; see note 4                                                                   |
| 31  | No `cc` filter seen in the teamchat restart; no test settles it (6)           | VERIFIED | `teams/shutdown/v2host.go:221-243`; no `cc` match in `restart/v2.go`, `v2_test.go` or `shutdown/v2*_test.go` |

## Notes (not counted)

1. `retoken` and the team restart are not identical. `retoken` closes with `/exit` only
   (`sessions/retoken.go:201`); the team restart compacts first. A record marked
   fresh-if-no-conversation with none to resume is left running by the team restart
   (`teams/restart/v2.go:108-109`) but is not refused by `retoken`'s judgement.
2. `declare` and the restore's own start of an unrecorded session create records through the Go
   writer (`sessions/seatpass.go:203-209`), so "first written" holds for a launch from a terminal.
3. Step 4 says "after a reboot, then `set-going`". The code asks for it after any hand restore
   that follows the boot's set-going unit (`sessions/restore.go:584-586`), reboot-related or not.
4. The teamchat paragraph of that help speaks of `ccy` sessions only
   (`teams/restart/restart.go:125-128`); the `cc` promise is in the agent-bus part above it.
