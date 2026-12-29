# Plan 00044: delegated lock contract

**Status**: Complete (delivered in f017dc2a5)
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

Issue 324: a delegated play lock is released by closing alone, so whatever the child leaves
running keeps it. This plan decides whether that is meant, and says so where the lock is defined.

## Design

The child needs the holder's own descriptor. It cannot take the lock itself: the holder would have
to let go first, and another run could take it between the holder's checks and its play.

- The holder ends first: the kernel closes its descriptor and the child's copy keeps the hold, so
  no second play starts beside the running one.
- A run is cancelled: the child is signalled and, after the grace, only that process is killed. A
  play it started may still be running. Closing keeps that play's hold; unlocking would admit a
  second play beside it.
- A play leaves a long-lived process behind: the hold stays until that process ends, and later runs
  are refused as busy. This is the same as for a hold taken by the script side, which also lets go
  by closing.

Decision: a delegated hold ends when the last process holding the descriptor ends. That is the
contract of `Delegate`, not an exception to the flock rule, which judges direct `flock` calls only.

## Goals

- `Delegate` states the contract and a test holds the code to it.
- The flock rule's text no longer lists the delegated lock as something left uncovered.

## Non-Goals

- Changing what the flock rule reports.

## Tasks

### Phase 1: state and pin the contract

- [x] ✅ **Task 1.1**: test that a delegated hold outlasts `Release` while the child runs
- [x] ✅ **Task 1.2**: state the contract on `Delegate` and in the rule's text

## Success Criteria

- [x] The test fails when `Release` unlocks a delegated hold
- [x] The gate is green

## Delivery & Milestones

- Contract, test and rule text: f017dc2a5 (issue 324)
