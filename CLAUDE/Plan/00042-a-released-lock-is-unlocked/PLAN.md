# Plan 00042: a released lock is unlocked

**Status**: In Progress
**Created**: 2026-12-25
**Owner**: dev
**Priority**: High

## Overview

A flock belongs to the open file description, not to one descriptor. While a process is starting a
child, the child holds a copy of every descriptor until it execs, so closing the parent's
descriptor does not yet let the lock go. A lock is let go by unlocking it (`LOCK_UN`), then
closing.

The launcher tests run in parallel since Plan 00040 and many start processes, so a test that lets a
lock go by closing can find it still held: `TestBuildLockStopsNothingWhenTheBuildEndedWhileAsking`
fails that way. Production code releases the same way in places.

## Goals

- Every lock ccy's Go code takes is let go by unlocking it, held by a project rule.
- The failing test passes at a repetition count at which it fails on the unfixed tree.

## Non-Goals

- The locks the bash launcher takes with `flock(1)`.
- A play lock delegated to a child is still released by closing alone (issue 324).

## Tasks

### Phase 1: the evidence

- [ ] ⬜ **Task 1.1**: the named test red on the unfixed tree, repetition count stated
- [ ] ⬜ **Task 1.2**: the class counted: every place that lets a lock go by closing

### Phase 2: the detector

- [ ] ⬜ **Task 2.1**: one package takes and lets go of locks; a project rule fails a direct
  `Flock` call elsewhere, red on the current tree

### Phase 3: the fix

- [ ] ⬜ **Task 3.1**: every instance uses the package
- [ ] ⬜ **Task 3.2**: the test green at the same repetition count

## Success Criteria

- [ ] The full gate and CI pass, and an independent reader agrees

## Delivery & Milestones

- Not delivered yet.
