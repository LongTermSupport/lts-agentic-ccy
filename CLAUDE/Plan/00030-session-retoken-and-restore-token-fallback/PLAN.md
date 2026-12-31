# Plan 00030: session retoken and restore token fallback

**Status**: In Progress
**Created**: 2026-12-21
**Owner**: dev
**Priority**: High

## Overview

Moving a session to another account token is done by hand today: stop the session keeping its
record, declare it again with `--replace` and the record's arguments plus a new `--token`, restore
it, and check which token it runs on. The owner's rule is that a job likely to be done more than
once is durable tooling, not a procedure.

The cause is that restore reuses the `--token` a record holds even when that account has no usage
left, so a restored session stops at the weekly-limit prompt. `restore` already judges the
recorded token (`tokenRefusal`: used up, expired, missing, unreadable) and refuses the restore; it
never chooses another.

## Goals

- One `ccy-sessions` verb that moves a session to another pool token in one safe step, optionally
  setting `--model` in the same step, with a `--dry-run` that says what it would do and changes
  nothing.
- `restore` starts a session on a token with usage left when its recorded token has none, instead
  of stopping, and says which token it chose and why.
- Every step is tested first, through fakes, with an independent review.

## Non-Goals

- No new way to renew or create a token: renewing needs a person at a browser.
- No change to the token pool's layout or to the token failover timer, except Task 2.4.
- No token value anywhere: the verb takes and prints token NAMES only.
- The `ccy-sessions` model and role columns are a separate unit, queued after this one.
- Three record defects found beside this work, each its own issue and unit: declare flips restore
  on ([234](https://github.com/LongTermSupport/lts-agentic-ccy/issues/234)); a multi-team seat with
  no record gets one record per team, taken right after Phase 1
  ([235](https://github.com/LongTermSupport/lts-agentic-ccy/issues/235)); a kill can lose the record
  `--stop` said it kept ([236](https://github.com/LongTermSupport/lts-agentic-ccy/issues/236)).

## Tasks

### Phase 1: the re-token verb

- [x] ✅ **Task 1.1**: Test first, then `ccy-sessions retoken NAME TOKEN [--model M] [--dry-run]`:
  it refuses a name that is not a pool token, a session with no record, and a live session unless
  told to stop it; it keeps the record while the session is stopped, writes the record again with
  the new `--token` (and `--model` when given) through the same record store `declare` uses, and
  restores it, then reads back which token the restored session runs on and fails if it is not
  the one asked for. `--dry-run` prints the record it would write and the steps, and writes and
  stops nothing. Every refusal says what was left as it was.
- [ ] ⬜ **Task 1.2**: The usage text, the help test and the changelog line for the verb.

### Phase 2: restore chooses a token with room

- [ ] ⬜ **Task 2.1**: Test first: a record carries an allowed-token list, written by
  `declare --allow-token NAME` (repeatable; the record's own `--token` must be in it), and a
  record pinned to one token is the list of one (`declare --pin-token NAME` is that list). The
  list is part of the record, so a restart or restore keeps it. A session that is one of a group
  of sessions is declared with that group's list: a group uses only its own set of tokens.
- [ ] ⬜ **Task 2.2**: Test first, then restore falls back when the recorded token is used up,
  expired or unreadable: it picks, among the tokens of the record's allowed list only, the valid
  token with the most usage left, writes the choice into the record (so the next restore starts
  on it), and says which token replaced which and why. It never picks a token outside the list.
  When no allowed token has room, or the usage cannot be read, it stops and reports, naming the
  record, as it does today: it never borrows another group's token. A pinned record whose token
  is used up stops the same way. A record with no list is not changed by the fallback.
- [ ] ⬜ **Task 2.3**: A test shows a token's value is never read, printed or logged by the
  fallback, and `retoken` refuses a token outside the record's allowed list.
- [ ] ⬜ **Task 2.4**: Test first, the expiry rule: the token failover moves a running session
  whose token expires within a day, at its next idle moment, to a permitted token with room
  (issue 176).

### Phase 3: independent review and landing

- [ ] ⬜ **Task 3.1**: An independent read-only review of each phase before it lands, then a signed
  merge with CI, as for every unit.

## Success Criteria

- [ ] One verb moves a session to another token and, with `--model`, another model, and its dry run
  changes nothing.
- [ ] Restore picks a permitted token that has room: a record whose token has no usage left starts
  on an allowed token with room, and says so.
- [ ] Token lists keep each group on its own tokens: the fallback never chooses a token outside
  the record's allowed list, and with no allowed token having room it stops and reports.
- [ ] A token's value is never read, printed or logged by either.

## Delivery & Milestones

- Phase 1 and phase 2 each land as their own signed merge.
