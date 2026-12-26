# Plan 00046: build steps stop on a failed download

**Status**: In Progress
**Created**: 2026-12-26
**Owner**: dev
**Priority**: Medium

## Overview

Every download in the image's Dockerfile, the example Dockerfiles and the Dockerfile examples in
the documentation stops the build when the transfer fails, and every pipeline in a `RUN` step
reports the failure of any of its commands.

A Go check in the QA module reads the tracked Dockerfiles and the `RUN` examples in the
documentation with the shell parser the QA module already uses, and holds both properties.

## Goals

- A `curl` in a `RUN` step or a documented example carries `--fail`.
- A `RUN` step with a pipeline sets `pipefail`.
- QA fails on a step that does neither.

## Reach of the check

- It reads the tracked Dockerfiles and `.md` and `.txt` files outside `qa/` and `CLAUDE/`.
- Any short option cluster holding `f` counts as `--fail`; a value written into a cluster (after
  `-o`, say) is not told apart.

## Non-Goals

- Linting Dockerfiles for anything else.
- Changing what is downloaded or how it is verified.

## Tasks

### Phase 1: the check

- [ ] ⬜ **Task 1.1**: tests for the check on fixture text, seen red
- [ ] ⬜ **Task 1.2**: the check, and its run over the repository seen red

### Phase 2: the fixes

- [ ] ⬜ **Task 2.1**: fix every step and example the check names
- [ ] ⬜ **Task 2.2**: image version bump and changelog entry

## Before a push

Every stage CI's go-qa job runs, from the repository root:
`GOFLAGS=-p=4 go -C qa tool go-qa --root .. run --no-fix`

## Success Criteria

- [ ] The check is green on the repository and red on a step without either property.
- [ ] The gate passes.

## Delivery & Milestones

- Plan created.
