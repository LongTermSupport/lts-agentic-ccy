# Plan 00033: seat usage snapshot

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: ccy
**Priority**: Medium

## Overview

A seat needs its own token's usage windows without a credential and without running ccy (issue 182;
the consumer is teamchat's per-seat token board). The host writes one snapshot file per seat on a
user timer, into a per-seat directory that the seat sees read-only. The file's shape is the
contract recorded on the issue.

Design:

- The session launch (`_ccy-network-policy launch`, the Go step every session's `run` goes through)
  makes the seat's host directory under `$XDG_RUNTIME_DIR/ccy/usage/<container>/` and mounts its
  `view/` read-only at `/run/ccy/usage`. No launcher bash changes. A launch with no `ccy-token`
  label (CI) gets no mount.
- The token's name sits beside `view/`, outside the mount.
- `_ccy-session-usage-snapshot` reads the usage once and writes each seat's `view/usage.json` by
  atomic replace. It runs ccy's reader in its own process: `ccy` is a shell alias, which a unit
  does not find. `ccy-sessions usage-snapshot enable|disable|status` manage its user timer.
- A token that cannot be reported gets both windows null with a `status` and a closed `reason`.
- `captured_at` is when the figures were fetched, so the reader's 15-minute rule judges the figures.

## Goals

- A running seat reads `/run/ccy/usage/usage.json` in the contract's shape, at most 15 minutes old.
- No token name, value or host path is in the file.

## Non-Goals

- Running ccy inside a seat.
- Giving a session started before this a mount: it gets one at its next launch.
- Installing the command or enabling its timer on a host: the installer's job.

## Tasks

### Phase 1: the writer and the mount

- [x] ✅ **Task 1.1**: the projection and the writer, red first (`internal/seatusage`)
- [x] ✅ **Task 1.2**: the mount at launch, red first (`internal/netpolicy`)
- [x] ✅ **Task 1.3**: the command, its units and its class (`cmd/ccy-session-usage-snapshot`)
- [x] ✅ **Task 1.4**: `docs/ccy.md` and the changelog, saying a running seat needs a relaunch

### Phase 2: proof on a host

- [ ] ⬜ **Task 2.1**: after a release, a relaunched seat on a host with the timer enabled reads a
  fresh snapshot

## Success Criteria

- [x] A test proves a credential-shaped string in the environment never reaches the file
- [x] A test proves the file holds exactly the contract's fields, with and without figures

## Delivery & Milestones

- Issue 182
