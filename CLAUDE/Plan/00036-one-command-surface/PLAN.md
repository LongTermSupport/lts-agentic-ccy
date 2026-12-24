# Plan 00036: one command surface

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: Medium

## Overview

`ccy`, `ccy-sessions` and `ccy-teams` overlap, `restore --dry-run` prints a wall of text, and it is
not clear how to start or restart the seats of a team (issue #280). This plan designs one command
surface with output a person can act on.

## Goals

- One verb per case: start a seat, restart a stopped one, restore after a reboot, switch token,
  see what runs.
- Human output of one line per seat, running or stopped, with the one safe next command.

## Non-Goals

- No build before the design has been reviewed by someone who did not write it.

## Tasks

### Phase 1: design

- [ ] ⬜ **Task 1.1**: draft the design in `design.md`, the bare `--teams` record defect included.
- [ ] ⬜ **Task 1.2**: independent review of the draft; take or answer each finding.

## Success Criteria

- [ ] A reviewed design with a recommended default for each open question.

## Delivery & Milestones

- Issue #280 opened with this plan.
