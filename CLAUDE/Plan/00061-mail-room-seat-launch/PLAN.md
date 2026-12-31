# Plan 00061: mail room seat launch

**Status**: Not Started
**Created**: 2026-12-31
**Owner**: dev
**Priority**: Medium

## Overview

Issue 381: a team's mail-room seat reads mail that came from outside and posts one notice about it.
ccy starts it with that one tool and no other, restricted by the launcher as well as by teamchat
and the project. The issue holds what must be true; this plan holds how ccy does it.

It follows the reader seat of [Plan 00060](../00060-reader-seat-launch/PLAN.md), which is the
model for a duty the launcher walls, and needs a ccy image carrying a teamchat with the room seat
(v0.1.77 or later).

## Goals

- A declared mail-room duty starts Claude Code with the one tool teamchat declares for the seat,
  `mcp__teamchat-room__mail_notice`, and no permission bypass.
- The launcher's restriction holds with teamchat's own guard absent.

## Non-Goals

- The reader seat, and what posts mail to the team.
- The notice tool itself: it is teamchat's.

## What teamchat provides

- `teamchat room-mcp`: the MCP server `teamchat-room`, offering `mail_notice`.
- `TEAMCHAT_ROOM_SEAT`, set to anything for `teamchat run`, locks the seat: its tool guard then
  refuses every other tool.
- Delivery into the session through the inbox socket.

## Design

### The command line

`--mcp-config` naming only `teamchat room-mcp`, `--strict-mcp-config`, `--tools ""`,
`--permission-mode dontAsk`, `--disable-slash-commands`, and an allow rule for the one tool. ccy
writes the MCP configuration; the project cannot add to it. Each flag is checked against the CLI
reference and on the pinned version before it is relied on.

### The wall

A third profile in `internal/seatwall`: the liaison's allowlist shape, with the checkout
read-only, the team membership, and no forge token or SSH key. `TEAMCHAT_ROOM_SEAT` is set by
ccy, and a launch that carries the duty without it is refused.

## Open questions

- Where the duty is declared: the path the liaison seat uses (its membership and the bash
  launcher) or a Go command as the reader's. The bash launcher does not grow either way.
- The network: the seat needs the team bus and the model service. Whether it is closed to those
  two, as a reader is to one, is stricter than the issue asks.
- Whether delivered text can reach `@path` or slash command expansion on the inbox socket with the
  options above. To settle by trying it, before Phase 3.

## Tasks

### Phase 1: settle

- [ ] ⬜ **Task 1.1**: the declaration path and the network, from the open questions.
- [ ] ⬜ **Task 1.2**: the flags and the expansion question, tried on the pinned Claude Code.

### Phase 2: the wall

- [ ] ⬜ **Task 2.1**: tests for what the mail-room profile strips, adds and refuses, then the
  profile.

### Phase 3: the command

- [ ] ⬜ **Task 3.1**: the locked command line, the MCP configuration and the lock variable.

### Phase 4: proof

- [ ] ⬜ **Task 4.1**: a run on the real Claude Code.

## Success Criteria

- [ ] In Task 4.1's run the seat has the declared tool and no other, receives a delivery, and
  expands no `@path` or slash command in the delivered text.
- [ ] Each refusal of the wall has a test.

## Delivery & Milestones

- Plan written.
