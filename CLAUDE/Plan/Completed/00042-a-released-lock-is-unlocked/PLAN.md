# Plan 00042: a released lock is unlocked

**Status**: Complete (531e9e6fe)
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

- [x] ✅ **Task 1.1**: red on the unfixed tree. The named test was not reproduced there; a test of
  the new package, releasing by close alone, failed 3 runs of 3 (331, 428 and 455 of 3000 releases)
- [x] ✅ **Task 1.2**: the class counted: 24 places let a lock go by closing

### Phase 2: the detector

- [x] ✅ **Task 2.1**: `internal/flock` takes and lets go of locks; the rule `project_flock_owner`
  fails a direct `Flock` call elsewhere

### Phase 3: the fix

- [x] ✅ **Task 3.1**: every instance uses the package
- [x] ✅ **Task 3.2**: the package test green, three runs with the race detector

## Success Criteria

- [x] The full gate and CI pass, and an independent reader agrees

## Delivery & Milestones

- Landed in 531e9e6fe (pull request 325), released in v0.1.87.
