# Plan 00028: seat managed settings rollout

**Status**: Not Started
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Issue 217 ships `/etc/claude-code/managed-settings.json` in the image, so a seat cannot block on a
terminal prompt. A laptop trial (on the issue, ccy 0.1.66) found that removing the file live lifts
the deny at once, but putting it back live does not take; a resume into a new container does. The
docs say a running seat can be given the file by `podman cp` with no restart. That is wrong, and the
copy also lands the file as 0600 where the image has 0444.

This plan decides the rollout route: what ships, how running seats pick the file up, and how the
file mode is kept.

## Goals

- A running seat gets the deny by a resume into a container made from the current image, never by a copy.
- Whatever places the file leaves it root-owned and 0444, as the image does.
- `docs/ccy.md` states the route the trial proved, and no other.

## Non-Goals

- Changing the file's content: the allowlist test still holds it.
- Host seats: the file needs root on the host, so they get the deny by flag at their next launch.

## Tasks

### Phase 1: Route

- [ ] ⬜ **Task 1.1**: Replace the `podman cp` paragraph in `docs/ccy.md` with the resume route.
- [ ] ⬜ **Task 1.2**: Make a launch into an existing container check the file's presence and mode, and say so when it is absent or not 0444.
- [ ] ⬜ **Task 1.3**: Test both through the exec fakes; add a changelog line.

## Success Criteria

- [ ] No doc tells a person to copy the file into a running container.
- [ ] A test fails when the launch finds the file missing or not 0444.

## Delivery & Milestones

- Not delivered. Tracked by issue 217.
