# Fact check: design.md (plan 00036)

Checked by reading the current tree. Nothing was run, so every verdict rests on the code and help
text. `teams/` and `sessions/` below mean `internal/teams/` and `internal/sessions/`; `launcher`
means `files/var/local/claude-yolo/claude-yolo`.

25 claims: 13 verified, 11 refuted, 1 unverifiable.

## Refuted, most consequential first

**R1. `ccy-teams restart` does not start a stopped session** (sections 1 and 5 step 3).
A v1 team's restart is refused outright (`teams/app.go:218`, `teams/restart/restart.go:185`). For
a teamchat team, only live sessions become jobs; offline and idle members are listed as left out
(`teams/restart/v2.go:55-73`, help at `restart.go:125-130`).
Changes: the "restart a stopped seat" row, step 3 of the procedure, and `--team` in the proposal,
which is new behaviour rather than a rename. The first sentence about `restart` in
`teams/usage.txt:196-204` describes the refused v1 path.

**R2. It does not restart a running session in place through its supervisor** (section 2, first
bullet). For the only teams it accepts, it closes the session (`/compact`, then `/exit`) and
starts it again from its record; nothing waits for the supervisor (`teams/restart/v2.go:23-29`,
`:116-172`). A session with no conversation to resume is left running and reported failed
(`v2.go:104-109`).
Changes: the proposed `restart` behaviour is not "what `ccy-teams restart` does today". The
in-place path is v1 code that cannot be reached.

**R3. A running `cc` session is not left alone** (section 2 first bullet, section 5 last line).
The teamchat path makes a job of every live session on ccy's tmux that holds a seat, with no
launcher filter (`teams/shutdown/v2host.go:221-243`). `prepareV2` has none either
(`teams/restart/v2.go:78-113`), and `start` handles `cc` (`teams/restart/jobs.go:359`).
"Left running" is the v1 rule (`restart.go:118`). I found no `cc` case in `restart/v2_test.go`.
Changes: a person following section 5 would have a `cc` session closed. Test this before the
design states either behaviour.

**R4. `ccy-teams restore` restores nothing today** (section 1, first bullet).
The verb is always refused: `case "restore": return a.refuseV1(...)` (`teams/app.go:484-485`).
Changes: there is no working verb to rename to `restore-server`. The choice is to remove it or
keep the refusal; an alias that "does what it did" (section 5) would only refuse.

**R5. Record writers** (section 4). "One writer does not judge: `PutRaw`" is wrong. A `ccy`
session's record is created by the bash `ccy_registry_write` (`lib/tmux-session.bash:417`,
`lib/session-registry.bash:265-324`), which never applies the restore's replay refusal. The same
function rewrites records for network, SSH key and compose answers. The Go judge is
`registry.Store.Write` only (`internal/registry/registry.go:199-205`).
The bare `--teams` behaviour holds, for another reason on a normal launch: the launcher replaces
the arguments with the chosen list before it enters tmux (`launcher:921-929`, `:1214`).
`registry.go` `SetTeams` covers Quick Launch, `cc` and team changes.
Changes: "No further build is proposed" rests on this.

**R6. `ccy-teams restart` is not the only way to restart a running session, and one session can be
restarted** (section 1 table and third bullet). `ccy-sessions retoken NAME TOKEN` closes one
running session, rewrites its record and restores it (`sessions/retoken.go:145-243`). No check
there refuses the token it already has. It does not compact, and it refuses a no-restore record.
`restart-vm` also restarts every session, with a machine reboot.

**R7. `restore --dry-run` does not print the whole command** (section 1, fourth bullet).
It prints `would start <name> in <dir>, resuming its conversation, on team <t>`; the replayed
command line is deliberately left out (`sessions/restore.go:664-665`, `:804-823`). These lines go
to stderr. A running record gets a `skip` line and an "if it were not running" line (`:636-641`).
Changes: phase 1 and the `--verbose` full command need a new reason, or go.

**R8. `ccy --list` does not exist** (section 1, "See what runs"). No such flag is in the launcher,
its libraries or `cmd/claude-yolo`; the launcher has `--list-tokens`, `--list-containers` and
`--list-unattended`. The closing "Not verified" line repeats it.

**R9. The boot units do not run `verify-restore` on an ordinary reboot** (section 1, "After a
reboot"). They run `restore` and `set-going` (`internal/bootunits/units.go:49`, `:64`). The third
runs `restart-vm --post-boot` (`units.go:77`), which verifies only when `restart-vm` left a state
file (`sessions/restartvm.go:191-200`).

**R10. The boot units do not use `restore NAME`** (section 2, "Migration"). The unit runs
`ccy-sessions restore` with no name (`units.go:49`).

**R11. `restore --check` does not detect every bad record on disk** (section 4). With the restore
unit not enabled it judges nothing and exits 0, and it skips no-restore and opencode records
(`sessions/restore.go:334-342`, `:401-411`). This also limits step 2 of section 5.

## Claims table

| No. | Claim (section)                                                                         | Verdict                                         | Evidence                                                                                                    |
| --- | --------------------------------------------------------------------------------------- | ----------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| 1   | Start a seat: `ccy --teams`, picker new session, `declare` then `restore NAME` (1)      | VERIFIED                                        | `launcher:262-272`; `sessions/usage.txt:10-11`, `:128-152`, `:240-267`                                      |
| 2   | Restart a stopped seat: `restore NAME`, `ccy-teams restart`, plain launch (1)           | REFUTED (R1)                                    | `teams/restart/v2.go:55-73`                                                                                 |
| 3   | Restart a running one: `ccy-teams restart` only; no restart for one seat (1)            | REFUTED (R6)                                    | `sessions/retoken.go:199-243`                                                                               |
| 4   | After a reboot: three verbs, run by the boot units (1)                                  | REFUTED (R9)                                    | `bootunits/units.go:49-77`                                                                                  |
| 5   | Switch token: `retoken`, `record-token` (cc only, run by cc), `ccy --token` (1)         | VERIFIED                                        | `sessions/usage.txt:268-293`                                                                                |
| 6   | See what runs: `-l`, `ccy-teams` overview, `ccy --list` (1)                             | REFUTED (R8)                                    | no `--list` in `launcher`                                                                                   |
| 7   | Stop: `ccy --stop`, picker End, `end-stopped`, `shutdown` (1)                           | VERIFIED                                        | `launcher:300-301`; `sessions/picker.go:216`; `sessions/usage.txt:312`; `teams/usage.txt:175`               |
| 8   | Sources named (1)                                                                       | VERIFIED                                        | the three files hold that help                                                                              |
| 9   | `restore` means two things (1)                                                          | REFUTED (R4)                                    | `teams/app.go:484-485`                                                                                      |
| 10  | `wind-down` means two things (1)                                                        | VERIFIED                                        | `sessions/usage.txt:53-73`; `teams/winddown/winddown.go:148-167`; the team one compacts only large sessions |
| 11  | `--dry-run` prints the whole command per record (1)                                     | REFUTED (R7)                                    | `sessions/restore.go:804-823`                                                                               |
| 12  | Restart of a running session is in place, by the supervisor (2)                         | REFUTED (R2)                                    | `teams/restart/v2.go:23-29`                                                                                 |
| 13  | A running `cc` session is named and left (2, 5)                                         | REFUTED (R3)                                    | `teams/shutdown/v2host.go:221-243`                                                                          |
| 14  | `restore-off` keeps the record; a later launch turns it on (2)                          | VERIFIED                                        | `sessions/restoreoff.go:14-40`; `usage.txt:294-299`                                                         |
| 15  | `restore NAME` serves the boot units (2)                                                | REFUTED (R10)                                   | `bootunits/units.go:49`                                                                                     |
| 16  | Program-read lines: `would fail`, `--check`, `verify-restore`, result lines (3)         | VERIFIED                                        | `sessions/restore.go:613`, `:377-387`; `sessions/usage.txt`; `RESTORABLE` has no why                        |
| 17  | Fixed by issue #117, changelog 3.124.688 (4)                                            | VERIFIED                                        | `docs/ccy-changelog.md:1437-1445`                                                                           |
| 18  | The writer refuses what restore would; bare `--teams` saved with the seats (4)          | VERIFIED for the Go writer and the outcome only | `registry/registry.go:195-205`, `:257-281`; see R5                                                          |
| 19  | Only `PutRaw` does not judge (4)                                                        | REFUTED (R5)                                    | `lib/session-registry.bash:265-324`                                                                         |
| 20  | Failover uses `PutRaw` to put a record back byte for byte (4)                           | VERIFIED                                        | `internal/tokenfailover/act.go:140-168`; no other non-test caller found in sessions, teams, tokenfailover   |
| 21  | `restore --check` is the detector for a bad record on disk (4)                          | REFUTED (R11)                                   | `sessions/restore.go:334-342`, `:401-411`                                                                   |
| 22  | Infrastructure plays call ccy commands (5)                                              | UNVERIFIABLE-HERE                               | read the plays in the repository that holds them                                                            |
| 23  | Steps 1, 2, 5: `-l`, `--check`, `retoken --dry-run` (5)                                 | VERIFIED                                        | `sessions/usage.txt:40-41`, `:153-200`, `:280-293`; see R11                                                 |
| 24  | Steps 3, 4, 6: team restart lists and asks; `restore NAME`; `verify-restore --wait` (5) | VERIFIED as commands                            | `teams/restart/v2.go:39-46`; `sessions/usage.txt:128-139`, `:206-226`; see R1 and notes                     |
| 25  | `ccy-teams restore` exists and has a behaviour to keep under an alias (5)               | VERIFIED that it exists                         | `teams/app.go:484`; its behaviour is a refusal, see R4                                                      |

## Notes on the procedure in section 5

These are gaps, not counted claims.

- Step 4 then step 6: a `restore NAME` after boot needs `ccy-sessions set-going NAME`
  (`sessions/restore.go:584-603`). Without it the entry stays pending and `verify-restore` reports
  `SETTING-GOING` (`internal/restore/verdict.go:285`).
- Step 4: a record marked no-restore is skipped, so `restore NAME` starts nothing
  (`sessions/restore.go:401-405`).

## Verbs that do one of the design's cases and are left out

`ccy-sessions` (`sessions/usage.txt`):

- Start or restart: `restore` with no NAME also starts each teamchat seat that has a conversation
  in its checkout but no record (`:149-152`).
- Restart a running one: `retoken` (`:280`); `restart-vm`, the whole machine (`:85`).
- Switch token: `failover enable|disable|status`, the automatic move (`:363`).
- Stop: the picker's "Close it", with or without compacting (`:8-9`); `--retire` on `ccy --stop`
  (launcher help) also removes the record.
- See: `token-report`, which token each session runs on (`:410`).

`ccy-teams` (`teams/usage.txt`):

- Start a seat: the picker's "Start a ccy session" (`:42`); `seats add` (`:357`); a bare
  `ccy --teams` through `choose-teams` (`:236`).
- Restart a stopped seat: `seats recent`, which resumes a seat no session holds (`:350`).
- Restart a running one: `session add` relaunches a session that was on no team, once (`:542`).
- Stop: `remove <team>` (`:165`); the picker's "Close every session" (`:62`).
- After a reboot: the picker's "Restore after a reboot" line, per seat (`:54`).
- See: `--graph` (`:97`); `session list` (`:536`).
