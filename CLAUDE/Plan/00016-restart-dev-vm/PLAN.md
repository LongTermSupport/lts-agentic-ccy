# Plan 00016: restart dev vm

**Status**: In Progress
**Created**: 2026-12-16
**Owner**: dev
**Priority**: High

## Overview

One command, run unattended by an agent or a timer, restarts a dev VM that hosts Claude sessions: it
winds down and compacts every session (container and LXC), refuses to reboot if any session did not
compact, reboots, restores, sets going and verifies each recorded session, and prints a per-session
table. Issue 206 holds the acceptance.

It composes the released `ccy-sessions` verbs (`wind-down`, `reboot`, `restore`, `set-going`,
`verify-restore`) and never reimplements them. Every external effect sits behind an interface with a
fake, and the planner is a pure function, so `--dry-run` prints exactly what the run path executes.

## Goals

- `ccy-sessions restart-vm` (name settled in Task 1.1) with a dry-run that changes nothing.
- A read-only preflight that names each blocker (busy session, unrestorable record, missing credential
  prompt, token with no usage) and stops the run before the first change.
- A compact-all barrier: the reboot is unreachable unless every session compacted; on failure every
  session is left running and the failures are named.
- A per-session table (session, kind, compacted, restored, verified, failure reason), non-zero exit when
  any row failed. Session ids only: no secret and no install name is printed.

## Non-Goals

- Reimplementing wind-down, restore or verify.
- A power-cut reboot path. The reboot is the in-VM route, or an outside hook the operator declares.
- The post-boot units of Plan 00012 (boot units): this plan reuses them and never duplicates them.

## Tasks

### Phase 1: Preflight and dry run

- [x] ✅ **Task 1.1**: The pure planner and the preflight (session inventory, blockers as data, the plan
  printer), with a red test for each refusal first. The command is `ccy-sessions restart-vm`; it takes
  only `--dry-run` until the run path lands.

### Phase 2: Wind down

- [x] ✅ **Task 2.1**: Parallel compacting wind-down with the refuse-on-failure barrier
  (`RunToReboot`; `ccy-sessions restart-vm --no-reboot` runs it and never reboots).

### Phase 3: After the reboot

- [x] ✅ **Task 3.1**: Post-boot restore, set-going, verify and the table; a state file written before the
  reboot so the table covers the whole run; running twice is safe (`restart-vm --post-boot`; the state
  is kept after a passed barrier; the reboot route of Task 4.2 keeps it before it requests the reboot,
  and a unit declared by the host's provisioning runs `--post-boot` after the boot, which Task 5.1
  documents and asks for).

### Phase 4: LXC and the reboot route

- [x] ✅ **Task 4.1**: LXC sessions in the same pass through the declared wind-down contract
  (`wind-down [--wait S] [--dry-run]`, `verify`; exit 0 done, 1 not finished or failed, 2 usage).
  The guests are the operator's declaration (`restart-vm-guests`), reached by lxc-attach or ssh.
- [x] ✅ **Task 4.2**: The reboot step: in-guest `systemctl reboot`, an optional declared outside hook,
  timer windows read as declared data with a margin, refusal on a pending foreign reboot warning.

### Phase 5: Delivery

- [x] ✅ **Task 5.1**: Entry point, docs section, version bump: the `restart-vm` section of
  `docs/ccy.md`, the changelog entry, `CCY_VERSION`, and the release tag; the one-shot unit that runs
  `restart-vm --post-boot` after the restore unit is the host provisioning's, requested of it on
  issue 206 with its exact command, since this repository ships no unit files.
  The going-down warning before the wind-down (`notice`, on by default) is in this unit, at the
  coordinator's direction.
- [ ] ⬜ **Task 5.2**: One real run on a dev VM, daytime, on both coordinators' go; its table reported.

## Success Criteria

- [ ] Each refusal has a test that failed before the code existed.
- [ ] The Go gate and CI are green on the landing merge commit.
- [ ] A real run's table is reported on issue 206.

## Delivery & Milestones

- Plan filed; design comments on issue 206.
