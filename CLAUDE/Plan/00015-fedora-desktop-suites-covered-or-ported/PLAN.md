# Plan 00015: fedora desktop suites covered or ported

**Status**: In Progress
**Created**: 2026-12-14
**Owner**: dev
**Priority**: High

## Overview

ccy's extraction from fedora-desktop leaves 17 test suites there that exercise ccy code. Before
those suites are dropped from fedora-desktop, each must end in one of two states: COVERED (every
case of the suite is asserted by a named ccy test) or PORTED (the missing cases are written here,
in Go, and merged). A suite is never dropped on a subject-level match.

A first pass at subject level (what each suite tests against what ccy's tests name) sorted the
suites into five groups; the groups are the phases below. Each task ends in a per-suite table in
this plan's `suites/` folder: one row per case of the suite, naming the ccy test that asserts it,
or MISSING. A MISSING case joins the port list of the same task and is written in Go, because new
tooling and tests here are Go, never bash.

## Goals

- Every one of the 17 suites is COVERED or PORTED, with its table committed.
- No case is dropped on a hunch: a row names a test or says MISSING.

## Non-Goals

- Porting a bash library's behaviour that ccy has since replaced with different behaviour: such a
  case is marked SUPERSEDED with the reason, and the owner of the behaviour confirms it.
- Dropping the suites from fedora-desktop: that is that repository's change, made after this plan.

## Tasks

The case-by-case reads of Phases 2 to 5 are read-only and run on at most three sub-agents at once,
each writing its table here and replying briefly (the coordinator's ruling, for this work only).
Ports are taken from the extraction seats on a `ci/port-<suite>` topic branch with signed commits;
this repository's merger reviews, runs the gate and lands them.

### Phase 1: Confirmed ports (the code exists here and nothing tests it)

- [ ] ⬜ **Task 1.1**: `test-ccy-container-menus` (the container menus of `lib/docker-health.bash`).
- [ ] ⬜ **Task 1.2**: `test-ccy-lifecycle` (`--max-age`, `--run-for`, `--until`; `lib/session-lifecycle.bash`).
- [ ] ⬜ **Task 1.3**: `test-ccy-restart-request` (`lib/restart-request.bash`, the supervisor's restart contract).
- [ ] ⬜ **Task 1.4**: `test-ccy-teams` (`--teams <seat>@<team>` and the headless Quick Launch).
- [ ] ⬜ **Task 1.5**: `test-cc-teams` (the agent team bus library `cc-teams.bash`).

### Phase 2: Probably ports

- [ ] ⬜ **Task 2.1**: `test-ccy-compose-restore` (the questions that would start a project's compose services).
- [ ] ⬜ **Task 2.2**: `test-ccy-network-disconnect` (`--disconnect` and the saved default network).

### Phase 3: Partly covered

- [ ] ⬜ **Task 3.1**: `test-ccy-image-build-lock` (18 Go tests against 124 checks).
- [ ] ⬜ **Task 3.2**: `test-ccy-restore-askpass` (one Go table test against 87 checks).

### Phase 4: Covered at subject level, to prove case by case

- [ ] ⬜ **Task 4.1**: `test-ccy-gitignore-safety`.
- [ ] ⬜ **Task 4.2**: `test-ccy-network-version-probes`.
- [ ] ⬜ **Task 4.3**: `test-ccy-token-mode`.
- [ ] ⬜ **Task 4.4**: `test-ccy-token-usage-command`.
- [ ] ⬜ **Task 4.5**: `test-ccy-tmux-targets` (a real tmux server: it cannot run where tmux is absent).

### Phase 5: Large Go test trees, last

- [ ] ⬜ **Task 5.1**: `test-ccy-teams-command` (the `ccy-teams` command, 1630 lines).
- [ ] ⬜ **Task 5.2**: `test-ccy-sessions-reboot` (`ccy-sessions` notify, reboot, restore).
- [ ] ⬜ **Task 5.3**: `test-ccy-sessions-take-over` (the Ctrl-T key of the picker).

## Success Criteria

- [ ] All 17 suites have a committed table with no case unaccounted for.
- [ ] Every MISSING case is a merged Go test, or SUPERSEDED with its reason confirmed.
- [ ] The independent reviewer has read the ports, and the gate is green on each landing.

## Delivery & Milestones

- First-pass triage sent to the coordinator; the ruling split the work as above.
