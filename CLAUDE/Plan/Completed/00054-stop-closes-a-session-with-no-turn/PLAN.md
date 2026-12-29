# Plan 00054: stop closes a session with no turn

**Status**: Complete (f8bd1b35d)
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

`ccy --stop NAME` compacts a session before closing it. A session that has not had a first turn
has nothing to compact, and is to be closed by the same command. The wind-downs before a
reboot and of a team ask the same question of the same lookup and are part of it. A session
counts as having had no turn only when nothing at all is at its transcript's path.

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
- [x] ✅ **Task 1.3**: the change, with the reviewer's verdict before the landing (topic yes on
  d9284e787, landing yes on f8bd1b35d).

## Success Criteria

- [x] The test of Task 1.2 failed before the change and passes after it, in CI.
- [x] So do the rows of the two wind-downs, W4 and WC2.
- [x] A session with something at its transcript's path that cannot be read is not treated as
  one with no turn, on all three paths, in CI. The team wind-down's row has two forms, a link
  to itself and a directory; the other two paths' rows add a link to nothing.

## Delivery & Milestones

- Delivered in f8bd1b35d.
- The first tests failed on 30c8be709 and pass from 0240974d2; the rows for something that
  cannot be read failed on 33cdaaf91 and pass from 261f5b651.
