# Plan 00027: fact check of the plan diff, second pass

Scope: claims added or changed by the diff, judged against the current working tree. No command was
refused. No go command was run. The Grep tool was not available, so searches used `git grep` and
`git ls-files`. Run evidence is from read-only `gh run view`, filtered to failed test names and
file:line. Paths are under `internal/`. The earlier report of the same day is left as it was.

14 claims: 14 verified, 0 refuted, 0 unverifiable.

## Refuted

None.

## Table

| #   | Claim                                                                       | Verdict  | Evidence                                                                                                                                      |
| --- | --------------------------------------------------------------------------- | -------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | "the restore reads its last lines ... before closing"                       | VERIFIED | `heldsession/heldsession.go:68-69`: capture, then kill                                                                                        |
| 2   | "(bounded, nothing token-shaped)"                                           | VERIFIED | `heldsession.go:16-22,81-104`: 5 lines of 200 runes; words holding `sk-ant-` or over 32 runes are hidden (a shape rule, not proof of secrecy) |
| 3   | "and says them after"                                                       | VERIFIED | `sessions/deadpane.go:73-76`                                                                                                                  |
| 4   | "reads the session again just before the close so a pane ... is left alone" | VERIFIED | `heldsession.go:61-67`                                                                                                                        |
| 5   | "Red by plant, runs 52181046569 (retire, declare)"                          | VERIFIED | run failed on both architectures; `held_test.go:12` (retire) and `:43` (declare) among the failures                                           |
| 6   | "52182453709 (re-token)"                                                    | VERIFIED | `TestRetokenDoesNotCloseAHeldSessionAsARunningOne` failed, `held_test.go:33`                                                                  |
| 7   | "The other commands are sites of Task 4.4"                                  | VERIFIED | Tasks 4.4.1 to 4.4.13 and the by-design list, `PLAN.md:103-155`                                                                               |
| 8   | run 52207802462: "the words, the no-wait pin and the unreadable list red"   | VERIFIED | four restart tests failed on both architectures, `restart_test.go` 162, 196 (words), 177, 183 (no wait), 207 (unreadable)                     |
| 9   | run 52208314408: "the unreadable list's words"                              | VERIFIED | `TestRestartRefusesWhenTheHeldSessionsCannotBeRead` failed at `restart_test.go:209`                                                           |
| 10  | the wind-down sites are tested with the pane a held session shows           | VERIFIED | `sessions/heldpane_test.go:50-65`; `teams/winddown/winddown_test.go:463-479`                                                                  |
| 11  | the restart-VM site is tested with that pane                                | VERIFIED | `sessions/heldpane_test.go:67-80`                                                                                                             |
| 12  | the team shutdown sites are tested with that pane                           | VERIFIED | `teams/shutdown/shutdown_test.go:195-217`, `lxc_test.go:168-169`, `v2host_test.go:316`                                                        |
| 13  | the team restart site is tested with that pane                              | VERIFIED | `teams/restart/restart_test.go:147-153` and the tests that call `failedStart`                                                                 |
| 14  | the three named tests are those tests                                       | VERIFIED | `sessions/heldpane_test.go:51,68`; `teams/winddown/winddown_test.go:273`                                                                      |

## Outside the diff

`sessions/deadpane.go:53-54`, the comment on `closeIfStillDead`, says it closes the session "saying
its last lines first". The code says them after the close (lines 57-76), as the plan now does.
