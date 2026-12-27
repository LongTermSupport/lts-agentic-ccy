# Plan 00048: seat role on session cards

**Status**: In Progress
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issues 103 and 112, as one unit. A seat line of `ccy-sessions` already takes the role from the
team's status record (`internal/sessions/seats.go`). Three parts of the two issues are left:

- The record's `role` is read and its `duty` is not, so a host seat reads "worker".
- A role that is unknown reads "role not recorded" with no reason.
- A role that comes from the session's own record, a copy taken earlier, looks the same as the
  team's answer.

## Goals

- A seat line shows the team's current duty for the seat, else its role.
- Where the team's record gives none and the session's record does, the line says so.
- "role not recorded" always carries its reason.

## Non-Goals

- `ccy-teams session list` (`internal/teams/hot/list.go`) shows the duty of the session's record.
  Neither issue names it; changing it waits for the coordinator's word.
- The seat picker's roles (`internal/sessions/seatpass.go`) and the decisions taken on the
  recorded duty (`internal/teams/hot/teamchat.go`) stay as they are.

## Places

| Place                               | Change                                     |
| ----------------------------------- | ------------------------------------------ |
| `internal/sessions/seats.go`        | duty before role; why no role; the source  |
| `internal/sessions/cards.go`        | `noRole` comment                           |
| `internal/sessions/picker.go`       | help text of a seat line, and its goldens  |
| `internal/sessions` `--list`, cards | both draw through `withSeats`, no own code |

## Tasks

### Phase 1: tests first

- [ ] ⬜ **Task 1.1**: a host duty in the team's record shows as `host`
- [ ] ⬜ **Task 1.2**: no record, an unreadable record and an unlisted seat each give their reason
- [ ] ⬜ **Task 1.3**: a role from the session's record is marked as that

### Phase 2: fix

- [ ] ⬜ **Task 2.1**: the places above, a changelog entry and the version step
- [ ] ⬜ **Task 2.2**: readers by sha, the gate, the landing

## Success Criteria

- [ ] The tests of phase 1 fail before the fix and pass after it.

## Delivery & Milestones
