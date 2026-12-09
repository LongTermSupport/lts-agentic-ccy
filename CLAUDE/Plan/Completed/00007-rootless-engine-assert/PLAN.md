# Plan 00007: rootless engine assert

**Status**: Complete, delivered in v0.1.9 (fb77d1e)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

ccy runs Claude Code with permissions skipped and the project mounted read-write, so its safety case
rests on the container engine being rootless (issue 135). The launcher already asks the engine for its
own report (`engine_assert_rootless`, `engine_rootless_verdict`; the Go twin is `internal/engine`
`RootlessVerdict`), and a rootful or unreadable answer stops the launch. The parity scenarios
`engine-podman-rootful`, `engine-docker-rootful` and `engine-info-fails` hold that.

The assertion sits at one place in the launcher, after the uid-0 guard, and the launcher runs engine
verbs before it: the recorded call list of `engine-podman-rootful` shows `podman run` (the token
validation, with the OAuth token in the container's environment) before `podman info` reads the
posture. `ccy --help`, flag validation and the token create and update flows run a container the same
way. The class is a security-relevant fact the engine owns, read after the work that depends on it.

## Goals

- No engine verb that runs, builds or changes anything reaches an engine whose posture has not been
  read as rootless, on any launcher path.
- A rootful or unreadable report refuses at the first such verb, with the existing diagnosis.
- The detector is part of the gate and was red before the fix.

## Non-Goals

- The uid-0 guard, which stays as it is.
- Changing `engine_rootless_verdict` or the Go `RootlessVerdict`: both already treat unknown as a
  refusal.

## Decisions

- The gate is in `container_cmd`, the one wrapper every launcher engine call goes through: a verb
  outside a short read-only list asks `engine_assert_rootless` first, once per process, fail closed.
  An unknown verb is gated, never allowed.
- The verified state is a plain shell variable, never exported: an environment that carries it into
  a launch would be a way round the check. A child process re-asks.
- The Go side is the same class: `internal/engine` runs the token check, `--help` and the stop and
  remove verbs of the Go front. Its gate is `Engine.requireRootless` at the one place every call
  passes, with the same read-only list, one posture ask per engine and its copies, and the bash
  diagnosis as the error text, so the two launchers refuse in the same words (E15).
- The posture is asked with the OAuth and GitHub tokens unset in the question's environment, in
  both languages: the token reaches only the container, by name.
- The existing call after the uid-0 guard stays, so its refusal output and position for a normal
  launch do not move.

## Tasks

### Phase 1: the detector

- [x] ✅ **Task 1.1**: A difftest check that no recorded launcher call list of a refused-posture
  scenario holds a verb that runs or changes anything; scenarios for `--help`, flag validation and the
  token create flow with a rootful engine.
  - Acceptance: red on the current launcher.

### Phase 2: the fix

- [x] ✅ **Task 2.1**: The gate in `container_cmd` and in `Engine.requireRootless`; goldens re-recorded with `-update`.
  - Acceptance: the detector green, every other golden changes only by the added `info` call.
- [x] ✅ **Task 2.2**: Docs and the launcher version, release.

## Success Criteria

- [x] CI green on the commit the release names, the release verified.

## Delivery & Milestones

- Delivered in d387eaa (the bash gate, detectors, launcher 0.1.9) and fb77d1e (the Go engine gate),
  released as v0.1.9. No container engine ran in the build environment: the engine's reports are
  fakes in the parity harness and the unit tests.
