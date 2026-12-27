# Plan 00049: team wind down compacts at once

**Status**: In Progress
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issue 171 asks that a wind-down compacts every idle session at once, so none waits long enough for
its prompt cache to expire. `ccy-sessions wind-down` already does: `internal/sessclose` steps every
session on each pass. `ccy-teams wind-down <team>` does not: it gives one session at a time the
turn to compact, the coordinator first (`internal/teams/winddown/windstep.go`, `nextCompaction`).
Its LXC members are compacted by the same pass.

## Goals

- `ccy-teams wind-down` types `/compact` into each session as soon as that session has answered,
  whatever the other sessions are doing.
- A session whose box is not idle and empty is never interrupted, and is named at the end.

## Non-Goals

- `ccy-sessions wind-down`, checked and not changed: it compacts together already, and
  `--idle-only` leaves a session in a turn out and names it.

## Places

| Place                                 | Change                                       |
| ------------------------------------- | -------------------------------------------- |
| `internal/teams/winddown/windstep.go` | no queue and no turn                         |
| `internal/teams/winddown/compact.go`  | answered goes straight to the wait for a box |
| `internal/teams/winddown/winddown.go` | preview and help text                        |

## Tasks

### Phase 1: tests first

- [ ] ⬜ **Task 1.1**: every answered session is typed `/compact` while another still compacts
- [ ] ⬜ **Task 1.2**: a session whose box is not idle is named and holds nobody up

### Phase 2: fix

- [ ] ⬜ **Task 2.1**: the places above, a changelog entry and the version step
- [ ] ⬜ **Task 2.2**: readers by sha, the gate, the landing

## Success Criteria

- [ ] The tests of phase 1 fail before the fix and pass after it.

## Delivery & Milestones
