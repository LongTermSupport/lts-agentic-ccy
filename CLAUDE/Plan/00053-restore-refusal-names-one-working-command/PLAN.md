# Plan 00053: restore refusal names one working command

**Status**: In Progress
**Created**: 2026-12-29
**Owner**: dev
**Priority**: High

## Overview

`ccy-sessions restore` refuses to start a session fresh when its checkout records a conversation
that may be the session's own, and names how to resume it. For a teamed session with no seat
record the command it names is refused. The seats command is to take the session's name as well,
reading the seats from the session's record, so the refusal can name a command that is accepted
and no person types a seat number.

## Goals

- The refusal names a command that is accepted, after which the restore starts the session.
- Where no command would be accepted, it says what is missing.
- No text has a person type a seat number.

## Non-Goals

- Changing when the restore refuses.
- Setting anything the seats form does not set today.
- Touching a real session, record or conversation.

## Tasks

### Phase 1: the text change that was tried

- [x] ✅ **Task 1.1**: rows red on made-up state for a refusal that names the seat list.
- [x] ✅ **Task 1.2**: that text change. It is refused by the seat number rule and is reverted
  before Phase 2.

### Phase 2: the command takes the session's name

- [x] ✅ **Task 2.1**: design and rows in [ROWS.md](ROWS.md), with the reviewer's yes and the
  coordinator's GO.
- [x] ✅ **Task 2.2**: the rows red in CI (run 52503616131).
- [x] ✅ **Task 2.3**: the input form, the refusal text, the usage text and the documentation
  (0677773ef; manual full run 52508527341 green).
- [ ] ⬜ **Task 2.4**: plants per condition, and the reviewer's verdict on the exact head.
- [x] ✅ **Task 2.5**: rows for the refusals and reports the coverage floor found unrun, proven
  by plant, not red first (rows head 0b81408a029c green with coverage, run 52522634438; plants
  run 52523786947, the 11 rows red and no other; reverted tree-equal). The plants were committed
  before the reviewer had read the base run; read afterwards, base green.

## Success Criteria

- [ ] Every change row was red in CI before the change and passes after it, the analyzer with it.
- [ ] The reviewer's verdict is recorded before the landing.

## Delivery & Milestones

- Not delivered yet.
