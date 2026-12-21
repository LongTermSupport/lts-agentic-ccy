# Plan 00030: session retoken and restore token fallback

**Status**: Not Started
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
- No change to the token pool's layout or to the token failover timer.
- No token value anywhere: the verb takes and prints token NAMES only.
- The `ccy-sessions` model and role columns are a separate unit, queued after this one.

## Tasks

### Phase 1: the re-token verb

- [ ] ⬜ **Task 1.1**: Test first, then `ccy-sessions retoken NAME TOKEN [--model M] [--dry-run]`:
  it refuses a name that is not a pool token, a session with no record, and a live session unless
  told to stop it; it keeps the record while the session is stopped, writes the record again with
  the new `--token` (and `--model` when given) through the same record store `declare` uses, and
  restores it, then reads back which token the restored session runs on and fails if it is not
  the one asked for. `--dry-run` prints the record it would write and the steps, and writes and
  stops nothing. Every refusal says what was left as it was.
- [ ] ⬜ **Task 1.2**: The usage text, the help test and the changelog line for the verb.

### Phase 2: restore chooses a token with room

- [ ] ⬜ **Task 2.1**: Test first, then restore falls back when the recorded token is used up,
  expired or unreadable: it picks the pool token with the most usage left that is valid, writes
  the choice into the record (so the next restore starts on it), and says which token replaced
  which and why. When no token has room, or the usage cannot be read, it stops as it does today.
  A record the owner pinned (declared with a flag saying the token must not change) is never
  changed: the flag is part of this task's design and is settled with the coordinator before
  building.
- [ ] ⬜ **Task 2.2**: The fallback never runs unattended against a token the record declared
  required, and a test shows a token's value is never read, printed or logged.

### Phase 3: independent review and landing

- [ ] ⬜ **Task 3.1**: An independent read-only review of each phase before it lands, then a signed
  merge with CI, as for every unit.

## Success Criteria

- [ ] One verb moves a session to another token and, with `--model`, another model, and its dry run
  changes nothing.
- [ ] A restore of a record whose token has no usage left starts on a token with room, and says so.
- [ ] A token's value is never read, printed or logged by either.

## Delivery & Milestones

- Phase 1 and phase 2 each land as their own signed merge.
