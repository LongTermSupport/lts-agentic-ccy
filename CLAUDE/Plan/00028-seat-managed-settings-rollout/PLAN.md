# Plan 00028: seat managed settings rollout

**Status**: In Progress
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Issue 217 ships `/etc/claude-code/managed-settings.json` in the image, so a seat cannot block on a
terminal prompt. A laptop trial (on the issue, ccy 0.1.66) found that removing the file live lifts
the deny at once, and that putting it back where its directory was also removed does not take; a
resume into a new container does. The case of the directory present and only the file copied back
was not tested. The docs say a running seat can be given the file by `podman cp` with no restart;
the trial does not support that, and the copy lands the file as 0600 where the image has 0444.

This plan decides the rollout route: what ships, how running seats pick the file up, and how the
file's mode and owner are kept. Never by a copy is a decision made on that evidence, not a finding
that a copy cannot work.

## Goals

- A running seat gets the deny by a resume into a container made from the current image, never by a copy.
- Whatever places the file leaves it root-owned and 0444, as the image does.
- `docs/ccy.md` states the route the trial proved, and no other.

## Non-Goals

- Changing the file's content: the allowlist test still holds it.
- Host seats: the file needs root on the host, so they get the deny by flag at their next launch.
- Closing issue 217. The LSP plugin prompt seed, the restore's ssh-key passphrase refusal, the CI
  runner seat's deny and the owner's open call on `denyInsteadOfPrompting` for host seats stay on
  that issue.

## Tasks

### Phase 1: Route

- [x] ✅ **Task 1.1**: Replace the `podman cp` paragraph in `docs/ccy.md` with the resume route.
- [ ] ⬜ **Task 1.2**: Make a launch into an existing container check the file is present, owned by uid 0 and mode 0444 (a copy by a non-root exec can be 0444 and still seat-owned, so a seat could edit it). When it is not, the launch is refused with a message naming the resume into a fresh container; a warning alone would leave the seat able to block on a prompt.
- [ ] ⬜ **Task 1.3**: Test the refusal for absent, wrong mode and wrong owner, and the pass, through the exec fakes; add a changelog line.

## Success Criteria

- [ ] No doc tells a person to copy the file into a running container.
- [ ] A test fails when the launch finds the file missing, not 0444 or not owned by root.

## Delivery & Milestones

- Not delivered. Tracked by issue 217.
