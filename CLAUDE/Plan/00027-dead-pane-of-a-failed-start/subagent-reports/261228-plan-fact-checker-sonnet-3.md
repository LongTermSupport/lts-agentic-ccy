# Fact check: held cc session claims (Task 4.4.12 and the first Task 4.4.13)

The refuted claim below and the repeated task number are fixed by the commits after this report.

Checked against the current tree. `PLAN.md` now names three runs where the supplied diff names
one; the current text is what is judged. Nothing was executed: verdicts are from reading.

## Refuted

### Claim 2: "Hot control ... refuses adding or moving it" (a held cc session)

The refusal exists only on the agent-bus (v1) path, and the shipped wiring never reaches it.

- `internal/teams/hot/cc.go:61` (`ccHeld`) is called from one place, `addTo`
  (`internal/teams/hot/add.go:32-35`).
- `internal/teams/hot/hot.go:253-256` refuses `add` and `move` on a v1 session before `addTo`,
  with the deactivation message, when `V1Deactivated` is set. `internal/teams/app.go:214` sets it.
- A teamchat (v2) session goes to `changeV2` (`hot.go:250-251`), then `addV2` or `moveV2`
  (`teamchat.go:281`, `:352`). Neither asks whether the session is held. The only
  `DeadSessions` calls under `internal/teams/hot` are `cc.go:62` and `list.go:82`.
- Such a held session is still located: `ccOnTeamchat` (`teamchat.go:75-86`) accepts any non-zero
  pane pid, and a held pane has one. `ccEnded` (`cc.go:93-99`) compares pids, so the wait does
  not treat it as ended either.
- `TestAddToAHeldCCSessionIsRefused` and `TestMovingAHeldCCSessionIsRefused`
  (`held_test.go:48-68`) use a v1 rig and the message "its tmux session is not running".

What it changes: the sentence holds only for v1 sessions with the deactivation switch off. For a
held teamchat cc session with a v2 membership, the code goes on to record and join, then waits
for the keeper. Task 4.4.12's add and move half is not shown to be done for the path users can
reach. It needs a check on the v2 path with a test, or the plan has to say the gap.

## Table

| #   | Claim                                                                                                             | Verdict           | Evidence                                                                                                                                                                                   |
| --- | ----------------------------------------------------------------------------------------------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | "Hot control leaves a held cc session out of its session list"                                                    | VERIFIED          | `internal/teams/hot/list.go:80-86` adds teamchat cc sessions, then deletes every held one; `TestAHeldCCSessionIsNotListed` (`held_test.go:24`)                                             |
| 2   | "and refuses adding or moving it"                                                                                 | REFUTED           | See above                                                                                                                                                                                  |
| 3   | "red in runs `52227305172` (list and add), `52229890162` (the screen's view) and `52231976871` (add and move)"    | UNVERIFIABLE-HERE | CI run results are not in the tree. A journal entry (`JOURNAL/2026-12-28/050402Z-action-218994.md`) records the first; the other two appear only in `PLAN.md`. The CI logs would settle it |
| 4   | "Wind-down is unchanged (`TestAPaneHeldAfterAnUnattendedStopFails`, `TestWindDownWithAHeldPaneHasNoLiveSession`)" | VERIFIED          | `internal/teams/winddown/winddown_test.go:273`, `internal/sessions/heldpane_test.go:51`; `internal/teams/winddown` has no `DeadSessions` use. Passing was not run                          |
| 5   | A held cc session counts at take-down until decided (`TestTakingATeamDownStillCountsAHeldCCSession`)              | VERIFIED          | `SessionsIn` (`list.go:356-395`) takes `runningCC` with no held filter; `internal/teams/ops/takedown.go:227` reads it; `held_test.go:33`. It reads v1 memberships only (`list.go:377`)     |

## Also seen

`PLAN.md` has two tasks numbered 4.4.13 (lines 151 and 154).
