# Plan 00058: stopped session leftovers

**Status**: Complete
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

Stopping a session and starting its work again under another session name should leave nothing
behind that holds the new one back, and a stop that says it kept the session's record should have
kept it.

## Goals

- A session that is no longer running, unlisted or listed with its launcher returned, does not hold
  back set-going of another on its conversation.
- A record said to be kept holds after the close, or the token failover's move, has written it
  back: nothing the ended session left running removes it.

## Non-Goals

- Changing the exit bound of a session that ends in time, or what a close kills.

## Tasks

- [x] ✅ **Task 1.1**: set-going counts only a running session as a conversation's owner.
- [x] ✅ **Task 1.2**: a close waits for the pane's child processes as well as the pane process.
- [x] ✅ **Task 1.3**: the token failover's move waits the same way, by the same code, before it
  writes the record back.

These tasks need behaviour that only a test with its own world shows; neither class is expressible
as a static rule, so each is held by its test.

## Known remaining cases

Both behave as before this plan:

- A later failover run that finds a session not running writes its kept record back without this
  wait.
- The system may stop the failover's service before the wait's bound ends; the kept copy then
  stays for a later run.

## Success Criteria

- [x] Each task's test is red before its change and green after it.

## Delivery & Milestones

Delivered in b11b64a01, landed in 6c0fa5c77.
