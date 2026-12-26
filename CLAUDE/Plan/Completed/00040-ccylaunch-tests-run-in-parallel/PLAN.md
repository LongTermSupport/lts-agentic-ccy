# Plan 00040: ccylaunch tests run in parallel

**Status**: Complete (delivered in b26d0eb23)
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

Issue 315. `internal/ccylaunch` is the largest single cost of the Go gate: its tests run one
after another, and each case starts the launcher as a process. No test dominates, so the gain
has to come from running tests that share nothing at the same time.

## Goals

- Every test that shares no process-wide state calls `t.Parallel`.
- Each test left serial says why where it stands.
- A project rule keeps it so. Not the `paralleltest` linter: the lint config holds each linter
  on for all code or off for all code, and this goal is one package's.

## Non-Goals

- No assertion changes, and no test removed, renamed or merged.
- Other packages.

## Tasks

### Phase 1: what cannot run in parallel

- [x] ✅ **Task 1.1**: read the helper packages and the package's own helpers for process-wide
  state (environment, working directory, umask, signals, standard streams, package variables)
- [x] ✅ **Task 1.2**: read for shared things outside the process (fixed paths, ports, tmux
  servers, writes into the repository tree)

### Phase 2: the change

- [x] ✅ **Task 2.1**: record the test names and count before (876)
- [x] ✅ **Task 2.2**: add `t.Parallel`; serial tests carry their reason
- [x] ✅ **Task 2.3**: the project rule, red before the change and green after; each serial test
  is named in it with its reason
- [x] ✅ **Task 2.4**: cap parallelism if memory is the limit, with the number and why. No cap:
  memory was not the limit (16 cores, 27 GB available)
- [x] ✅ **Task 2.5**: the 18 tests of three files, once the hooks daemon allowed the edit
  (claude-code-hooks-daemon#1159); the rule was red on all 18, and they pass under `-race`

### Phase 3: proof

- [x] ✅ **Task 3.1**: same names and count, green under `-race` five times
- [x] ✅ **Task 3.2**: one broken expectation still fails the package
- [x] ✅ **Task 3.3**: package time before and after at host load under 30, with the load.
  `go test -race`, 16 cores: before 610 s (load 22.0 to 8.1); after 103, 83, 87, 80 and 86 s
  (load 10.9 to 20.8)

## Success Criteria

- [x] The package time under `-race` falls, measured as Task 3.3 says
- [x] The full gate and CI pass, and an independent reader agrees

## Delivery & Milestones

- Baseline in issue 315: 510 s without `-race`, 959 s with it.
- Delivered in 7f36d2c6e (PR 320); Task 2.5 in b26d0eb23.
