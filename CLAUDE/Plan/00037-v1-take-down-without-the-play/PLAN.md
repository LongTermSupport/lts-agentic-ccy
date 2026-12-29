# Plan 00037: v1 take down without the play

Root problem: ccy-teams edits the team declaration before it checks that what the edit needs afterwards is there, and the declared take-down needs a play that fedora-desktop has removed.
Stops it coming back: every declaration edit that a later step must follow checks that step's means first (installer, sudo, play file on disk), and a test per route fails if the edit runs when the means is missing.

**Status**: In Progress
**Created**: 2026-12-24
**Owner**: dev
**Priority**: High

## Overview

Issue 299. Part 1 is fixed here: a declared agent-bus (v1) team is taken down by declaring it
absent and then running the installed `agent-bus-install remove`, the route an undeclared team
already takes. Part 2, ccy no longer reading the fedora-desktop v1 installer files, is built as
option A, which the team's coordinator approved (not the owner).

## Defect class

**An edit made before the means of the step it needs is checked.** The edit stands, the step
cannot run, and the declaration says something the machine does not do.

No static detector expresses it: the edit and the step that needs it are in different functions
and packages (a closure in `login`, `Setter.Change` down to `Setter.declare`), and which edit
needs which step is meaning, not syntax. It is held by tests.

Instances reachable today, all fixed:

| Route                                              | Edit                  | Means now checked first                                                         |
| -------------------------------------------------- | --------------------- | ------------------------------------------------------------------------------- |
| `ccy-teams remove` of a declared v1 team           | `state: absent`       | installer, Element play if the team is watched (before sessions come off), sudo |
| The list's coordinator and worker actions, v1 team | LXC member's role     | `play-agent-bus.yml` on disk                                                    |
| The list's Open in Element, v1 team, no profile    | Element profile entry | Element play on disk                                                            |

`checkPlay` judged a play's path only; it now also requires the file.

Dormant instances, not changed: the edits followed by `ApplyTeams` in the v1 create wizard, the
chooser's widen, the v1 settings screen, `lxc-add` and the picker's limit and description offers.
No route reaches them (Plan 00282 deactivation). Under Defence Before Fix, leaving them is the
owner's decision; the recommendation is to delete them with the rest of v1 (fedora-desktop Plan
00282 Phase 3) instead of guarding them.

## Goals

- A declared v1 team comes down with no `play-agent-bus.yml`.
- Nothing changes when the means of taking it down is missing.

## Non-Goals

- LXC members of a team taken down stay joined inside their containers: the play took them off,
  `agent-bus-install` does not. `ccy-teams remove` says which.
- Part 2 (below).

## Part 2: the choice

`internal/declare/verdict.go` only stats the installer files, to key a cache. The reader is
`declare.py status`, which ccy runs from the checkout and which hashes `agent-bus-install`, reads
`tuwunel.pin` and builds the `helpers/pingbus` bundle to tell `current` from `outdated`. Dropping
the Go list alone would change nothing and leave a stale cache. ccy also runs `declare.py` for the
`remove` edit, and `NeedCheckout` requires the file.

So ccy can stop reading those files only by giving up the "applied as declared" verdict for v1:

- **A (recommended)**: a v1 team can only be taken down and backed up. ccy works out its state in
  Go from the host_vars and the applied stamps (removed, needs a decision, built), shows no
  `current`/`outdated`, ports the one `state: absent` edit to Go, drops `verdict.go`'s
  lists and keys `NeedCheckout` on the host_vars. fedora-desktop can then delete `helpers/` for v1
  and the installer sources; hosts keep their installed `agent-bus-install` until the removal play.
- **B**: ccy drops v1 from the board and never edits the host_vars; `ccy-teams remove <team>` runs
  the installed installer, and the person deletes the entry by hand.

Until then fedora-desktop must keep the files (its Plan 00282, Task 4.2): without them
`declare.py status` fails, and `ccy-teams remove` stops there having changed nothing.

**A is approved** by the team's coordinator (not the owner).

Root problem: ccy still runs fedora-desktop's v1 helpers from the checkout for a system that only needs taking down and backing up.
Stops it coming back: a test that runs the board and `ccy-teams remove` on a checkout with no `helpers/` and no installer sources, and fails on any `helpers.agent_bus` process.

### Design of A

- **State, in Go** (replaces `declare.Client.Status` and all of `verdict.go`, `Bridge` included):
  declared `absent` with a stamp is decide/absent, without one removed; declared present with a
  stamp or a homeserver unit is built (new `ApplyBuilt`, word "built"), else unbuilt; a stamp with
  no entry is decide/undeclared. A stamp is `<team>.json` in the applied directory. `remove`
  accepts built and decide. The `ApplyCurrent`/`ApplyOutdated` constants stay for the unreachable
  v1 code.
- **The edit, in Go**: port `mark_absent` of fedora-desktop's `helpers/agent_bus/declare.py`
  (branch F44): set `state` and `purge` in the team's entry and keep every other line; refuse a
  key with nested lines; reparse and require absent and the purge value; keep a backup as its
  `write` does.
- **`host.NeedCheckout`** keys on the host_vars file, not `declare.py`.
- **Refused on a v1 row** (add to `v1Refused` in `picker/keys.go`): `actElement`, `actElementAll`,
  `actPassword`, `actCoordinator`, `actDemote`. These are the other reachable routes that run
  `declare.py` (`element`, `lxc-role`, `lxc-script`, `lxc-identity`) or change a v1 team.
- **Stays**: `remove`, `backup`, taking sessions and seats off, shutdown, wind-down, attach.
- **Release**: `CCY_VERSION` 0.1.84 in `files/var/local/claude-yolo/claude-yolo`, an entry in
  `docs/ccy-changelog.md`, and `internal/teams/usage.txt`.
- **Tests to rewrite** (they script `declare status`): `board/{collect,fetch,readsudo,redraw_cost,startup,graph,list,table}_test.go`,
  `picker/{helpers,offers,opencost,picker,sessions}_test.go`, `app_test.go`,
  `declare/{declare,reads,verdict}_test.go`, `teamtest/{world.go,world_test.go}`.

## Tasks

### Phase 1: take down without the play

- [x] ✅ **Task 1.1**: Tests of the defect
- [x] ✅ **Task 1.2**: The fix
- [x] ✅ **Task 1.3**: The Go gate in CI (part 1's own stale tests fixed with part 2)

### Phase 2: stop reading the v1 installer files

- [x] ✅ **Task 2.1**: A approved by the team's coordinator (not the owner)
- [x] ✅ **Task 2.2**: The red test, then the design of A, the version and the changelog

### Phase 3: the dormant instances

- [ ] ⬜ **Task 3.1**: the dormant instances are deleted in the unit that removes v1. Left for now
  (the team's coordinator, not the owner): the v1 take-down is not yet accepted and the code is
  still deployed.

## Success Criteria

- [x] Targeted tests and the Go gate pass
- [x] `ccy-teams remove` of a declared team runs no `play-agent-bus.yml`

## Delivery & Milestones

- Parts 1 and 2 delivered in 87fabf67a (v0.1.84); review fixes in 8b03f0e0c.
- Open: Task 3.1.
