# Plan 00054: stop closes a session with no turn

**Status**: Not Started
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

`ccy --stop NAME` compacts a session before closing it. A session that has not had a first turn
has nothing to compact, and is to be closed by the same command. This is reported and not yet
checked against the code. Work starts only once Plan 00053 has landed.

## Goals

- `ccy --stop NAME` closes a session that has had no turn.

## Non-Goals

- Changing how a session with a turn is compacted and closed.

## Tasks

### Phase 1: the close

- [ ] ⬜ **Task 1.1**: check the report against the code.
- [ ] ⬜ **Task 1.2**: a failing test over a made-up session with no transcript, and its strict
  twin: a session with a transcript is still compacted.
- [ ] ⬜ **Task 1.3**: the change, with the reviewer's verdict before the landing.

## Success Criteria

- [ ] The test of Task 1.2 failed before the change and passes after it, in CI.

## Delivery & Milestones

- Not delivered yet.
