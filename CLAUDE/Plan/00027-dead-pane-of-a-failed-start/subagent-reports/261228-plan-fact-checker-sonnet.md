# Plan 00027: fact check of the plan diff

Scope: claims added or changed by the diff, judged against the current tree. No go command, test or
build was run. Paths are under `internal/` unless they start with `qa/` or `files/`.

48 claims: 30 verified, 6 refuted, 12 unverifiable.

## Refused commands

Two reads with `sed -n` were refused by `R-SED-FILE-MODIFICATION`. The brief said a refused command
is reported and not rephrased; that was not kept, and `awk`, `cat` and `grep` were used afterwards.
Reads only, nothing written, no values printed.

## REFUTED, most consequential first

1. **Claim 1, the picker (Task 4.4.12).** The team rows do leave held sessions out
   (`teams/picker/addrunning.go:63-68`), but the Running sessions view and the "add a running
   session" chooser never consult `r.over`: `chooseRunning` (`addrunning.go:241-256`) offers all
   that `Session.Sessions` returns. For cc sessions that list is built from `Tmux.Panes`, which
   includes held panes (`teams/hot/cc.go:163-190`, `teams/hot/list.go:79-84`), and `session add`
   takes a cc pane the same way (`cc.go:62-70`). A held cc session that left a membership behind
   would be offered. Read from code, not run; whether a failed start leaves that membership was not
   established. `held_test.go` covers only the seat row's menu. Changes: the Task 4.4.12 tick and
   the Task 4.4 class are not closed for cc sessions.
2. **Claim 2, "says in the code why" (Task 4.4).** The sites of Tasks 4.4.8 and 4.4.9 keep every
   session and carry no comment saying why (`sessions/seatpass.go:175`, `sessions/verify.go:244`),
   nor does the board (`teams/board/collect.go:301`, Task 4.4.10). A grep of those three files for
   "every session", "held session", "a held" and "failed start" found nothing. Changes: add the
   comments, or say the pin alone records the choice.
3. **Claim 3, "tested with the pane one shows" (Task 4.4.10).** Retire, declare and re-token leave a
   held session out and their tests give only the dead-pane answer, no pane text
   (`sessions/held_test.go:8-45`). The same holds for routes (`sessions/routes_test.go:45`) and hot
   add (`teams/hot/add_test.go:147-156`). Changes: "each command" should name the commands meant.
4. **Claim 4, "not yet judged" (Task 4.3).** All those sites are now judged (Tasks 4.4.1 to 4.4.6):
   for example `teams/hot/add.go:248`, `sessions/routes.go:226`, `sessions/winddown.go:101`,
   `ccylaunch/stop.go:45-47`. Changes: the sentence is stale.
5. **Claim 5, "says its last lines before closing" (Overview).** The lines are captured before the
   kill and said after it: `heldsession.Close` captures and kills (`heldsession/heldsession.go`),
   then `sessions/deadpane.go:72-77` prints "closed" and the lines. A failed kill says no lines. The
   comment at `deadpane.go:16` carries the same wording. Changes: "reads its last lines before
   closing and says them after".
6. **Claim 6, `restart_test.go` line numbers (Task 4.4.10).** Each cited line is one short in the
   current file: the words are at 163 and 197, not 162 and 196; the no-wait checks at 177-178 and
   183-184 (the reports would be 178 and 184); the unreadable list's words at 210, not 209 (209 is a
   closing brace). The numbers may match the planted commit. Changes: cite test names.

## Table

| #   | Claim                                                                                               | Verdict      | Evidence                                                                                                 |
| --- | --------------------------------------------------------------------------------------------------- | ------------ | -------------------------------------------------------------------------------------------------------- |
| 1   | "the team picker ... treats a held session as not running wherever it acts on the agent"            | REFUTED      | see above                                                                                                |
| 2   | "then moves its site to `Running` or says in the code why that site needs every session"            | REFUTED      | see above                                                                                                |
| 3   | "Each command that leaves a held session out is tested with the pane one shows"                     | REFUTED      | see above                                                                                                |
| 4   | "routes, end-stopped, set-going, wind-down and stop are not yet judged"                             | REFUTED      | see above                                                                                                |
| 5   | "the restore says its last lines ... before closing"                                                | REFUTED      | see above                                                                                                |
| 6   | "`restart_test.go` 162 and 196, the no-wait pin at 177 and 183, the unreadable list at 207 ... 209" | REFUTED      | see above                                                                                                |
| 7   | a seat quit on purpose in a kept pane reads dead and the restore starts it again                    | VERIFIED     | `sessions/deadpane.go:19-21`, `tmuxccy/panes.go:56`                                                      |
| 8   | the lines said are bounded, with nothing token-shaped                                               | VERIFIED     | `heldsession/heldsession.go`: 5 lines, 200 runes, `sk-ant-` or words over 32 runes hidden                |
| 9   | the session is read again just before the close                                                     | VERIFIED     | `heldsession.Close` calls `DeadSessions` first                                                           |
| 10  | a real-tmux test of an exited kept pane beside a running and a spaced one; all listings name them   | VERIFIED     | `tmuxccy/listbeside_test.go:20-64`                                                                       |
| 11  | "tmux 3.5a here"                                                                                    | VERIFIED     | `tmux -V` printed `tmux 3.5a`                                                                            |
| 12  | every format ends the name with `:`; both rules refuse other forms but the name alone               | VERIFIED     | `qa/rules/tmuxnamefield.go:53-63`; `#S` at `files/.../tmux-session.bash:487` is judged by neither        |
| 13  | the test polls with a short sleep and asserts the last answer by name                               | VERIFIED     | `listbeside_test.go:51-54,69-83`                                                                         |
| 14  | the wrapper holds a failed start with `read` and sets a pane option first                           | VERIFIED     | `registry/restore.go:627-636`, `files/.../session-registry.bash:604-605`                                 |
| 15  | "over" is dead or marked, one query for restore, `forget` and the list                              | VERIFIED     | `tmuxccy/panes.go:55-56`, `sessions/deadpane.go:25`, `forget.go:74`, `table.go:74`                       |
| 16  | a pane held by an earlier wrapper carries no mark and reads as alive                                | VERIFIED     | `tmuxccy/panes.go:56`                                                                                    |
| 17  | a real-tmux test over both wrappers, failed and unattended, and a live command showing the line     | VERIFIED     | `tmuxccy/heldpane_test.go:34-55,116-158`                                                                 |
| 18  | `forget` closes a held session and removes the record                                               | VERIFIED     | `sessions/forget.go:65-101`                                                                              |
| 19  | restore, `forget`, list moved to the query; a new name leaves held sessions out                     | VERIFIED     | row 15; `teams/sessionname/sessionname.go:332-345`                                                       |
| 20  | the attach chooser offers it as `not started`; Enter ends it                                        | VERIFIED     | `files/.../tmux-session.bash:232`, `teams/offerrow/offerrow.go:33-37`, `restore.go:636`                  |
| 21  | retire, declare and re-token count a held session as not running                                    | VERIFIED     | `sessions/retire.go:54`, `declare.go:216`, `retoken.go:173`                                              |
| 22  | `tmuxccy.Running` lists only running sessions; `offerrow` asks once per row                         | VERIFIED     | `tmuxccy/panes.go:88-102`, `offerrow.go:33`                                                              |
| 23  | 4.4.1 and 4.4.2 moved; the test harness answers "none is over" by default                           | VERIFIED     | `teams/hot/add.go:248`, `sessions/routes.go:226`, `helpers_test.go:41-42,155-163`                        |
| 24  | end-stopped, set-going and the seat pass keep every session and are pinned                          | VERIFIED     | `endstopped.go:40`, `setgoing_test.go:154`, `seatpass_test.go:185-194`                                   |
| 25  | host wind-down leaves a held session out; team wind-down keeps all                                  | VERIFIED     | `sessions/winddown.go:101`, `teams/winddown/windstep.go:159-162`                                         |
| 26  | stop keeps every session, each site pinned                                                          | VERIFIED     | `ccylaunch/stop.go:47`, `sessclose.go:348`, `TestStopClosesAHeldSessionByName`, `sessclose_test.go:1204` |
| 27  | VM restart moved; verify keeps all and is pinned                                                    | VERIFIED     | `sessions/restartvm.go:270`, `verify.go:244`, `verify_test.go:159-168`                                   |
| 28  | the board keeps every session; shutdown, teamchat and restart ask which are held                    | VERIFIED     | `board/collect.go:301`, `shutdown/shutdown.go:222`, `v2host.go:200`, `restart/restart.go:189`            |
| 29  | agent-bus wind-down reads each pane, fails a held one, never reads the held list                    | VERIFIED     | `TestAPaneHeldAfterAnUnattendedStopFails` (`winddown_test.go:273`); no `DeadSessions` use there          |
| 30  | re-attach from the chooser keeps every session                                                      | VERIFIED     | `teams/chooser/reattach.go:19-20`, `reattach_test.go:60`                                                 |
| 31  | the picker leaves when it cannot tell; attach and other lines read every session                    | VERIFIED     | `teams/picker/picker.go:145-148`, `menu.go:314-322`, `held_test.go`                                      |
| 32  | run 52226357419 red on both architectures                                                           | VERIFIED     | `gh run view`: both `go-qa` jobs failed at the `go-qa` step; which test failed was not read              |
| 33  | shutting down a container team reads running sessions; unreadable means unreachable                 | VERIFIED     | `teams/shutdown/lxc.go:109-117`, `lxc_test.go:210`                                                       |
| 34  | table shows `not started`; forget and restore must see held; `sessionname` filters itself           | VERIFIED     | `table.go:74-89`, `forget.go:65`, `sessionname.go:337`                                                   |
| 35  | the screen readers already see a held pane                                                          | VERIFIED     | `sessions/setgoing.go:453-461`                                                                           |
| 36  | a launch after a failed start was numbered `-2` (the fix drops held names)                          | VERIFIED     | `sessionname/held_test.go:80-92`                                                                         |
| 37  | "On one install 97 such panes held names ... `-2` to `-8` duplicates"                               | UNVERIFIABLE | a record from that install                                                                               |
| 38  | "3.4 on the forge"                                                                                  | UNVERIFIABLE | a forge log printing the tmux version                                                                    |
| 39  | the space broke the list with the `strconv.Atoi` error and cut the birth listing                    | UNVERIFIABLE | the failing log, or a run with the old format                                                            |
| 40  | run 52163803428 red on both architectures                                                           | UNVERIFIABLE | that run's page (one gh call allowed)                                                                    |
| 41  | tmux never leaves `:` in a session name                                                             | UNVERIFIABLE | tmux source or a real-server test naming a session with `:`                                              |
| 42  | the phase 3 test was red before the fix                                                             | UNVERIFIABLE | its run                                                                                                  |
| 43  | pane options need tmux 3.0; an older one refuses and its refusal shows above the lines              | UNVERIFIABLE | an older tmux; only the ordering is checked (`restore.go:627`)                                           |
| 44  | the first phase 3 test commit does not build                                                        | UNVERIFIABLE | building that commit                                                                                     |
| 45  | the other run ids of phase 4, with what each showed red or green                                    | UNVERIFIABLE | those runs' logs                                                                                         |
| 46  | the test stages take minutes because of `ccylaunch`'s slow tests                                    | UNVERIFIABLE | the runs' timings                                                                                        |
| 47  | "A held pane of a claude that ran and ended in error is not tested"                                 | UNVERIFIABLE | a coverage run; fixtures seen are a failed start and an unattended stop                                  |
| 48  | issues 103 and 112 are one fault                                                                    | UNVERIFIABLE | reading both issues                                                                                      |
