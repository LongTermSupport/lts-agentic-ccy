# Plan 00054: stop closes a session with no turn

**Status**: In Progress
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

`ccy --stop NAME` compacts a session before closing it. A session that has not had a first turn
has nothing to compact, and is to be closed by the same command. The wind-downs before a
reboot and of a team ask the same question of the same lookup and are part of it.

## Goals

- `ccy --stop NAME` closes a session that has had no turn.
- The wind-down before a reboot skips such a session (row W4,
  `TestCompactSkipsASessionWithNoTurn`).
- The team wind-down reports it not compacted and does not fail (row WC2,
  `TestASessionWithNoTurnIsNotCompactedAndDoesNotFail`).

## Non-Goals

- Changing how a session with a turn is compacted and closed.

## Tasks

### Phase 1: the close

- [x] ✅ **Task 1.1**: check the report against the code.
- [x] ✅ **Task 1.2**: a failing test over a made-up session with no transcript, and its strict
  twin: a session with a transcript is still compacted.
- [ ] 🔄 **Task 1.3**: the change, with the reviewer's verdict before the landing.

## Success Criteria

- [ ] The test of Task 1.2 failed before the change and passes after it, in CI.
- [ ] So do the rows of the two wind-downs, W4 and WC2.
- [ ] A session with something at its transcript's path that cannot be read is not treated as
  one with no turn, on all three paths, in CI.

## Delivery & Milestones

- Not delivered yet.
