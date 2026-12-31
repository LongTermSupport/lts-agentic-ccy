# Plan 00058: stopped session leftovers

**Status**: In Progress
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

Stopping a session and starting its work again under another session name should leave nothing
behind that holds the new one back, and a stop that says it kept the session's record should have
kept it.

## Goals

- A session that is no longer running does not hold back set-going of another on its conversation.
- "record kept" holds after the close has returned: nothing the closed session left running removes
  the record.

## Non-Goals

- Changing the exit bound of a session that ends in time, or what a close kills.

## Tasks

- [ ] 🔄 **Task 1.1**: set-going counts only a listed session as a conversation's owner.
- [ ] 🔄 **Task 1.2**: a close waits for the pane's child processes as well as the pane process.

Both tasks need behaviour that only a test with its own world shows; neither class is expressible
as a static rule, so each is held by its test.

Why a session fails to end within the exit bound is not decidable from the code, and this plan
does not shorten such a stop.

## Success Criteria

- [ ] Each task's test is red before its change and green after it.

## Delivery & Milestones
