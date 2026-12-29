# Plan 00056: bash launcher port to go

**Status**: Not Started
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

ccy carries its launcher and libraries in bash. This plan ports them to Go, so that the tooling is
typed, unit tested and gated like the rest of the repository. It is the later work that Plan 00001
names under its non-goals.

The port goes from the leaves inward, so that each step replaces something with no unported
dependant of its own behaviour left behind, and the launcher is changed once its parts are Go.

## Goals

- Every bash file the launcher carries is replaced by Go, or is within the bash limits of
  [CLAUDE/QA.md](../../QA.md).
- Behaviour a user relies on is held by a test before the bash it describes is removed.

## Non-Goals

- New behaviour or changed commands. A change of behaviour is its own plan.
- Any code before the order of files is written down here.

## Tasks

### Phase 1: the order

- [ ] ⬜ **Task 1.1**: list the bash files with what calls each, and group them into leaf
  libraries, entrypoint and session scripts, and the launcher.

### Phase 2: leaf libraries

- [ ] ⬜ **Task 2.1**: port each leaf library, tests first, and remove the bash it replaces.

### Phase 3: entrypoint and session scripts

- [ ] ⬜ **Task 3.1**: port the entrypoint and session scripts, tests first.

### Phase 4: the launcher

- [ ] ⬜ **Task 4.1**: port the launcher, last.

## Success Criteria

- [ ] No bash file in the repository is over the bash limits.
- [ ] Each removed bash behaviour has a Go test that was seen to fail first.

## Delivery & Milestones

- Not delivered yet.
