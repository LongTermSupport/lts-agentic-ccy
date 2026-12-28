# Plan 00049: team wind down compacts at once

**Status**: Complete (`1d32856de`, `29756d3d2` and `79d7b4eb8`)
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issue 171 asks that a wind-down compacts every idle session at once, so none waits long enough for
its prompt cache to expire. `ccy-sessions wind-down` already does: `internal/sessclose` steps every
session on each pass. `ccy-teams wind-down <team>` does not: it gives one session at a time the
turn to compact, the coordinator first (`internal/teams/winddown/windstep.go`, `nextCompaction`).
Its LXC members are compacted by the same pass.

**Departure as built.** The issue says to skip a session in a turn and name it. A session whose box
is not idle is instead waited for, never interrupted, and named only if the window ends first: one
that comes idle inside the window is still compacted, only later. The default is as built, for the
owner to overrule.

**The turn that is removed.** The design it came from (WC4) is not in this repository, so its reason
for one compaction at a time is not recorded. Nothing in the code needs it: a compaction runs at the
model provider, not on this host, and each end is read from that session's own transcript or pane.
The cost: every session's compaction now starts together, one burst of provider usage instead of a
spread.

**The cache lifetime** of the issue cannot be shown by a test with a fake; what the tests show is
that no session waits for another's compaction.

## Goals

- `ccy-teams wind-down` types `/compact` into each session as soon as that session has answered,
  whatever the other sessions are doing.
- A session whose box is not idle and empty is never interrupted, and is named at the end.

## Non-Goals

- `ccy-sessions wind-down`, not changed: it compacts together already
  (`TestACompactionThatNeverEndsHoldsNoOtherUp` in `internal/sessclose`), and `--idle-only` leaves a
  session in a turn out and names it.

## Places

| Place                                 | Change                                       |
| ------------------------------------- | -------------------------------------------- |
| `internal/teams/winddown/windstep.go` | no queue and no turn                         |
| `internal/teams/winddown/compact.go`  | answered goes straight to the wait for a box |
| `internal/teams/winddown/winddown.go` | preview and help text                        |
| `internal/teams/usage.txt`            | the usage text's line                        |

## Tasks

### Phase 1: tests first

- [x] ✅ **Task 1.1**: every answered session is typed `/compact` while another still compacts, a
  host session or an LXC member (`TestEveryAnsweredSessionIsCompactedAtOnce`,
  `TestACompactionDoesNotWaitForAnothersToEnd`,
  `TestAnLxcMemberIsCompactedWhileAHostCompactionNeverEnds`)
- [x] ✅ **Task 1.2**: a session whose box is not idle is named and holds nobody up
  (`TestASessionWhoseBoxIsNotIdleIsNamedAndHoldsNobodyUp`)

### Phase 2: fix

- [x] ✅ **Task 2.1**: the places above, a changelog entry and the version step
- [x] ✅ **Task 2.2**: readers by sha, the gate, the landing. In main by merges `1d32856de`
  (ccy 0.1.100) and `29756d3d2`: no compaction turn is left (`nextCompaction` is gone;
  `internal/teams/winddown/windstep.go:239` steps each job's own compaction);
  `TestEveryAnsweredSessionIsCompactedAtOnce`,
  `TestAnLxcMemberIsCompactedWhileAHostCompactionNeverEnds`,
  `TestACompactionDoesNotWaitForAnothersToEnd` and
  `TestASessionWhoseBoxIsNotIdleIsNamedAndHoldsNobodyUp`
  (`internal/teams/winddown/compact_test.go:184`, `:202`, `:221`, `:367`).

### Phase 3: one source for the help text

- [x] ✅ **Task 3.1**: no check tied `internal/teams/usage.txt` to the help in `winddown.go`,
  so each stated the wind-down on its own and one went stale; give the two a single source.
  In main by `79d7b4eb8`, released as v0.1.116. The source is `winddown.Summary`;
  `TestTheUsageTextsWindDownIsTheCommandsOwnSummary` was red with the old hand-written entry,
  run `52247257032`. The help's "default No" and "with no terminal, --yes is required" are held
  by `TestTheQuestionDefaultsToNo` and `TestNoTerminalNeedsYes`.

## Success Criteria

- [x] The tests of phase 1 fail before the fix and pass after it.

## Delivery & Milestones
