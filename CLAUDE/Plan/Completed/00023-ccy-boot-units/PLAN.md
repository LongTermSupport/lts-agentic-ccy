# Plan 00023: ccy boot units

**Status**: Complete (delivered in merge commit f03907a01, ccy v0.1.49)
**Created**: 2026-12-17
**Owner**: dev
**Priority**: Medium

## Overview

Three user units finish a machine restart: the restore (starts the recorded sessions), the set-going
unit (types into their prompts once drawn) and the post-boot unit (finishes a restart that
`ccy-sessions restart-vm` began). All three only run ccy commands and are ordered by each other's
names, yet the installing play writes all three, so a ccy rename breaks the play silently and the
`PATH` class the unit rule guards (`project_unit_local_bin_path`) is out of its reach. The
installing repository's issue 627 waits on a released install command.

ccy owns the text of all three units and of the restore's passphrase drop-in, as it already owns the
failover units (`ccy-sessions failover enable|disable|status`). The new verb
`ccy-sessions boot-units enable|disable|status` writes them idempotently and enables the two that boot
wants, without starting anything: a restore started by an install would restart sessions that are
running. The installing play then calls the verb and keeps only what is the host's own: linger, and
the values it passes in.

## Goals

- `ccy-sessions boot-units enable` writes the restore, set-going and post-boot units and enables the
  restore and the post-boot unit, starting none of them; a second run writes and reloads nothing.
- Two optional host values are flags, never read from a file: `--ssh-passphrase-file PATH` (an absolute
  path written into the restore's drop-in, its contents never read) and `--compact-floor-tokens N`
  (a positive integer written into the set-going unit). Leaving a flag out removes what it wrote.
- Every unit name is one constant. The post-boot unit's `After=` and its wait loop use the set-going
  constant; the set-going unit's `After=` and the restore's `Wants=` use the restore and set-going
  constants. A test fails when a name is written twice or ordered after a name ccy does not define.
- `disable` and `status` mirror `failover`: disable stops and disables what is there and removes the
  units and the drop-in with its empty directory; status says installed, enabled and active.
- Documented in `docs/ccy.md` and the changelog; one release names it.

## Non-Goals

- Starting a restore, or running `restart-vm`, from the verb.
- Reading the passphrase file, or choosing its path.
- The installing play's switch to the verb (its own change, which closes issue 627).
- Changing what `restore`, `set-going` or `restart-vm --post-boot` do.

## Tasks

### Phase 1: The units, test first

- [x] ✅ **Task 1.1**: `internal/bootunits`: red tests for the unit texts: names are constants and
  referenced by constant, ordering lines name only defined units, every text carries the `PATH` line
  and an absolute `ExecStart`, the drop-in and the floor line appear only when asked for, and a
  relative or empty passphrase path and a non-positive floor are refused with the reason.

- [x] ✅ **Task 1.2**: The unit texts, ported from the installing play's current units (restore:
  oneshot, `Wants` set-going, wanted by `default.target`; set-going: exec, after the restore; post-boot:
  exec, after both, waiting out the set-going unit before `restart-vm --post-boot`).

- [x] ✅ **Task 1.3**: One home for the names, in the leaf package `internal/unitnames` (the units
  package imports it, and so can every package below). The restore and set-going names and the
  drop-in path are already literals in `compactfloor`, `tokenfailover`, `sessions` (`refusals`,
  `restore`, `declare`, `setgoing`, `verify`) and `teams/picker`; each switches to the constants. The
  post-boot name is new: no Go code names it today. The `teams/winddown` and `qa/rules/unitpath.go`
  mentions sit inside prose text, so the rule's definition decides them (see below), not an
  assumption. Detector first: a go/analysis rule fails a string literal that is a unit name, or a
  path ending in one, outside the defining package and tests, proven red on these literals, swept, blocking in the gate, then the
  fixes.

### Phase 2: Install without starting

- [x] ✅ **Task 2.1**: `internal/userunit` gains an enable-without-start mode and several enabled
  units; red test first: no `start`, no `--now`, a running restore is left alone. `failover` keeps its
  behaviour, proven by its existing tests.
- [x] ✅ **Task 2.2**: Disable removes the drop-in directory when it is left empty and never a
  directory with other files in it; red test first.
- [x] ✅ **Task 2.3**: `ccy-sessions boot-units enable|disable|status` in the sessions verbs, its
  usage text, the help-verb test list and its docs.

### Phase 3: Ship

- [x] ✅ **Task 3.1**: Changelog, `CCY_VERSION`, the Go gate, an independent review, landing and the
  release; issue comment, and the installing worker and the coordinator told the tag and the flags.

## Success Criteria

- [x] Each test named in Phase 1 and 2 failed before its code existed.
- [x] An enable on a host with a running restore changes nothing about what is running.
- [x] The unit texts name only units this package defines, proven by a test, not by reading.
- [x] The Go gate passes and CI is green on the landing merge commit.
- [x] The installing play can drop its three unit templates and call the verb (its change, reported).

## Delivery & Milestones

- Issue 627 of the installing repository; the ownership split was agreed with the coordinator.
