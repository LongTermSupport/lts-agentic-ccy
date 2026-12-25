# Plan 00041: clear callers git variables

**Status**: Complete (30afac9de)
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

Issue 318. The launcher and the entrypoint ask git about the project. Git takes the answer from
repository variables it inherits (`git rev-parse --local-env-vars` lists them), so they are
cleared before git is asked anything.

## Goals

- The launcher answers for the project with those variables set, proved by a test.
- A project rule fails a git command of ours that keeps them.

## Non-Goals

- No change to what the launcher asks git, or to the bash libraries.

## Tasks

### Phase 1: the detector

- [x] ✅ **Task 1.1**: project rule over Go git commands, red on the current tree (3 commands)
- [x] ✅ **Task 1.2**: sweep: the Go commands, the bash launcher, the entrypoint

### Phase 2: the change

- [x] ✅ **Task 2.1**: one list of the variables, held to what git itself prints
- [x] ✅ **Task 2.2**: the launcher clears them before the bash launcher runs
- [x] ✅ **Task 2.3**: the entrypoint clears them before its first git command

## Success Criteria

- [x] With the variables pointing elsewhere, the launcher and entrypoint answer for the project
- [x] The full gate and CI pass, and an independent reader agrees

## Delivery & Milestones

- Delivered in 30afac9de (PR 321), released as v0.1.86.
- The list git calls local includes `GIT_CONFIG_COUNT` and `GIT_CONFIG_PARAMETERS`, so
  configuration passed to the launcher that way does not reach it or its children.
