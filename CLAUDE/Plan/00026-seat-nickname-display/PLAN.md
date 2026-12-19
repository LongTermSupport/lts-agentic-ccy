# Plan 00026: seat nickname display

**Status**: In Progress
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Issue 219: a seat gets a short human nickname in the team's declaration, and ccy shows it where a
person looks for a seat: `ccy` output, `ccy-sessions` (the list, the status, the attach hints) and
the tmux window and session titles, next to the seat's id and never instead of it. A seat with no
nickname shows exactly what it shows today.

The source is the served roster: a team member carries an optional `nickname` (teamchat's design,
its issue 160: 1 to 24 code points; letters, digits, space, hyphen, underscore; never the shape of a
handle; unique in the team without case). The pinned teamchat (v0.1.25) has no such field, so this
plan builds ccy's side against a pluggable lookup, handle as the default, and fixture tests, and
nothing is released until teamchat ships the field and ccy pins it.

## Goals

- One package judges a nickname (the limits above) and builds the label shown for a seat, so no
  caller handles a raw nickname.
- ccy output and `ccy-sessions` show the label next to the id; a seat with no nickname, or one that
  fails the judgement, shows what it shows today.
- tmux titles carry the cleaned nickname, never a control character or an unvalidated word.

## Non-Goals

- Setting a nickname: the team declaration is teamchat's.
- Releasing before teamchat ships the field.

## Tasks

### Phase 1: the judgement and the label

- [x] ✅ **Task 1.1**: `internal/nickname`: `Valid` (the limits), `Label(id, nickname)` (the id
  alone for none or invalid, else `nickname (id)`), `FromMap`, tested first, with a space, a
  control character, an over-long word, a handle-shaped word and none.

### Phase 2: where it is shown

- [x] ✅ **Task 2.1**: the `ccy-sessions` list, the picker card and the Enter menu heading show
  the label (id first, nickname after), through `App.Nicknames` (a `Lookup`, none by default).
  There is no separate status or attach-hint line that names a session; the restore and verify
  lines name sessions in a machine-read form and are left as they are.
- [ ] ⬜ **Task 2.2**: tmux window and session titles carry the cleaned nickname. Blocked: it needs
  a host with tmux to check, which the coordinator routes to the laptop host seat.
- [ ] ⬜ **Task 2.3**: wire the lookup to the roster's `nickname`. The reader is done:
  `nickname.FromRoster` takes a status record's JSON, reads only each member's handle and
  nickname, tolerates a record with none (v0.1.25) and one with fields it does not know, drops a
  bad label and a case-fold repeat, and refuses only a file that is not JSON. Open: reading the
  team's status file, and the session-to-handle step that gives `App.Nicknames` its key. No
  release until teamchat tags the field (on its main as c5101f9, in no tag), and ccy does not
  import the untagged field: its own status reader is strict at the pinned v0.1.25.

## Success Criteria

- [ ] Output with and without a nickname; every listing still holds the id.
- [ ] A title built from a name with spaces or control characters is cleaned as titles are today.

## Delivery & Milestones

- Not delivered.
