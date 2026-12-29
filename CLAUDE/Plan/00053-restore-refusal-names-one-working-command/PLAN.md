# Plan 00053: restore refusal names one working command

**Status**: Not Started
**Created**: 2026-12-29
**Owner**: dev
**Priority**: High

## Overview

`ccy-sessions restore` refuses to start a session fresh when its checkout records a conversation
that may be the session's own, and names the commands that resume it or start fresh. For a session
record with such a conversation under the session's own name, on the other bus, the refusal is to
name one command, and that command is to be accepted in that state.

## Goals

- In that state the refusal names one command, and running it leads to a restore that starts the
  session.
- A test runs the named command against a made-up session record and a made-up conversation.

## Non-Goals

- Changing when the restore refuses.
- Touching a real session, record or conversation.

## Tasks

### Phase 1: the named command works

- [ ] ⬜ **Task 1.1**: a failing test over a made-up record and conversation that runs what the
  refusal names and expects the restore to start the session.
- [ ] ⬜ **Task 1.2**: choose the command with the reviewer before any code. One of:
  - the retire command accepts the state and the session record is kept. It then accepts what it
    refused, so it needs both tests, red first: a record that no longer reads that conversation is
    accepted and kept, and a record that still reads it is still refused. The change is listed for
    the owner as one that turns a refusal into an allow;
  - the refusal names only `forget`, saying that it removes the session record.
- [ ] ⬜ **Task 1.3**: the refusal names that one command, the command accepts the state, and the
  documentation of the restore says so.

## Success Criteria

- [ ] The test of Task 1.1 failed before the change and passes after it, in CI.
- [ ] The reviewer's verdict is recorded before the landing.

## Delivery & Milestones

- Not delivered yet.
