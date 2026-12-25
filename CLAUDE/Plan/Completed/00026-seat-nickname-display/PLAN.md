# Plan 00026: seat nickname display

**Status**: Complete (37dabe3f5, 09a6b8eb9)
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Issue 219: a seat gets a short human nickname in the team's declaration, and ccy shows it where a
person looks for a seat: `ccy` output, `ccy-sessions` (the list, the status, the attach hints) and
the tmux window and session titles, next to the seat's id and never instead of it. A seat with no
nickname shows exactly what it shows today.

The source is the team's declaration: its `nicknames` map, handle to name (teamchat's design, its
issue 160; the limits are teamchat's `proto.ValidNickname`). The pinned teamchat ships the field. A
host with no declaration shows the handle and the role the session recorded.

## Goals

- `ccy-sessions` (the list and the picker's cards) shows each team seat a session holds: team,
  nickname where one is declared, handle and role.
- A seat with no nickname, or an invalid one, shows its handle.
- tmux titles carry the cleaned nickname, never a control character or an unvalidated word.

## Non-Goals

- Setting a nickname: the team declaration is teamchat's.

## Tasks

### Phase 1: the judgement and the label

- [x] ✅ **Task 1.1**: a nickname is shown only where `proto.ValidNickname` accepts it, as
  `nickname (handle)`; ccy's own judging package is removed.

### Phase 2: where it is shown

- [x] ✅ **Task 2.1**: the `ccy-sessions` list and the picker card show a line for each team seat
  under its session: team, nickname and handle, role; narrow lines wrap between parts. The handle
  drops its host part unless two listed seats of a team would then read the same. A record that
  cannot be read is said once and never stops the list or an attach. There is no separate status
  or attach-hint line that names a session; the restore and verify lines name sessions in a
  machine-read form and are left as they are.
- [x] ✅ **Task 2.2**: attaching or taking over from `ccy-sessions` titles the session's window,
  and the terminal, with its seats' nicknames; checked against a real tmux server. The session
  keeps its name, which is its id. A plain `ccy` reattach does not title it.
- [x] ✅ **Task 2.3**: the nickname comes from the declaration, the role from the team's status
  record, else the duty the session's own record holds, else "role not recorded".

## Success Criteria

- [x] Output with and without a nickname; every seat line still holds the handle.
- [x] A title built from a name with spaces or control characters is cleaned: only a name
  teamchat accepts as a nickname reaches it.

## Delivery & Milestones

- Delivered in 37dabe3f5 and 09a6b8eb9, released as v0.1.80.
