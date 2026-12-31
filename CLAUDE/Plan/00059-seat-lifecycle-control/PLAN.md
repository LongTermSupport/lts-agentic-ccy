# Plan 00059: seat lifecycle control

**Status**: Not Started
**Created**: 2026-12-30
**Owner**: dev
**Priority**: Medium

## Overview

The ccy half of controlling a session's life from the same menus that list it: start, compact,
exit, shut down, restart with changes, freeze and thaw. Each is chosen, never typed. The verbs
and their open questions are in issue 100, freeze and thaw in issue 140; this plan orders the
work and does not restate them.

## Goals

- Every lifecycle action on a session or a placed seat is a menu line, with no name typed.
- One word per action in every front end.

## Non-Goals

- The team bus's half of the verbs.
- Changing a running session's token without a restart.

## Tasks

### Phase 1: the verbs a menu needs

- [ ] ⬜ **Task 1.1**: exit and shut down as one close, with or without a compaction, record kept
  (issue 100).
- [ ] ⬜ **Task 1.2**: restart with a validated change of launch settings, token first
  (issue 100).

### Phase 2: the menus

- [ ] ⬜ **Task 2.1**: start a placed seat from its menu (issue 376).
- [ ] ⬜ **Task 2.2**: list stopped sessions and delete their records (issue 377).
- [ ] ⬜ **Task 2.3**: freeze and thaw from the session list (issue 140).

## Success Criteria

- [ ] Each action above is run from a menu on a real session, typing no name.
- [ ] A shut down followed by a restore brings back the same conversations.

## Delivery & Milestones

- Nothing delivered yet.
