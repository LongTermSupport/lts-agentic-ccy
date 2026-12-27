# Plan 00052: parity fakes exit at once under race

**Status**: Complete (f0d58ce785)
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

The launcher parity tests stand the test binary in for every program the launcher calls, so each
call is a new process of that binary, started in an environment the sandbox builds. In a race
build a Go program sleeps for one second before it exits (`GORACE` option `atexit_sleep_ms`,
default 1000), and the built environment does not change it. A scenario makes many calls, so the
full run, which tests with `-race`, spends most of the package's time asleep (issue 369).

Outside a race build there is no race runtime and no such sleep: the same package without `-race`
takes about a minute in the same job.

This rests on a reading of the two job logs and the code. Task 1.1 measures it before any change.

## Goals

- The parity fakes exit without the sleep in a race build
- The package's time under `-race` is measured before and after

## Non-Goals

- Raising the test time limit
- Turning `-race` off for any test
- Changing which runs are full

## Tasks

### Phase 1: measure and test first

- [x] ✅ **Task 1.1**: time the `launch-image-older` scenario under `-race` as it is, then with
  `GORACE` set to `atexit_sleep_ms=0` in the sandbox's base environment, one run after the other,
  the load average noted at each
- [x] ✅ **Task 1.2**: the stand-in itself fails when a race build of it is started without that
  setting, so a path that builds its environment elsewhere fails its scenario; seen failing
  against the present base environment before Task 2.1. It knows a race build by a constant set
  in a file behind the `race` build tag

### Phase 2: change and landing

- [x] ✅ **Task 2.1**: the setting in the sandbox's base environment, if Task 1.1 bears it out; the
  goldens stay as they are, since the base environment is never recorded
- [x] ✅ **Task 2.2**: readers by sha, the gate, the landing. Two readers on 9e42467818 and on the
  merge f0d58ce785; the full suite on the merge, run 52084772476; pull request 371
- [x] ✅ **Task 2.3**: a comment on issue 369 with the two timings:
  <https://github.com/LongTermSupport/lts-agentic-ccy/issues/369#issuecomment-8116779535>

## Measurements

`launch-image-older` under `-race`, one run after the other, before the guard existed: the first
row on 0e05333493, the second on that commit with only the setting added to the base environment.

| Base environment                | Scenario time | Load before (1, 5 min) | Load after |
| ------------------------------- | ------------- | ---------------------- | ---------- |
| As it was                       | 58.64 s       | 3.48, 3.91             | 3.04, 3.70 |
| With `GORACE=atexit_sleep_ms=0` | 6.52 s        | 2.88, 3.65             | 3.12, 3.67 |

Later runs of the same scenario, on the finished code:

- Red, on 6b567b2fd4 with the runner's pid check added as a working change and no setting: the
  runner prints `the starter wrote no launcher pid` and, from the starter,
  `a race build started without GORACE=atexit_sleep_ms=0 sleeps before it exits`.
- Green, the same with the setting added: passes in 6.76 s.

The runner's pid check adds no new way to fail: a scenario with no pid file already failed where
the pid is read, and every scenario starts through the starter, which writes it first. It only
prints the starter's own error.

The whole package under `-race` on e5fbd11e1f, guard and setting in place: 279 tests and subtests
pass, none fails or is skipped, in 181.6 s.

The full suite on the forge at 2ab01d6611, run 52083021443, passed on both architectures. On amd64 the `test` stage
took 7 m 6 s, the parity package 244.18 s of it under race and coverage.

## Technical Decisions

- The setting is in the environment the sandbox builds, so every program started there gets it:
  the stand-ins and the Go front, which are race builds in a race run, and the bash launcher,
  which does not read `GORACE`. A run starts from `env -i`, so no caller's `GORACE` reaches it to
  be overwritten. The test process itself keeps the default.
- With no sleep, a race between a fake's exit and a goroutine still running in it may go
  unreported. The fakes are short stand-ins that answer and exit.
- The other places that run their own binary: the parity package (`os.Args[0]`,
  `os.Executable`) and one test of `cmd/ccy-session-usage-snapshot`, whose stand-in is not run by
  that test. No rule past Task 1.2 is planned.

## Success Criteria

- [x] The scenario's time under `-race` falls, by the two timings: on 0e05333493, without and
  with the setting (Measurements)
- [x] The parity goldens pass unchanged: run 52084772476 on f0d58ce785

## Delivery & Milestones

- Delivered in f0d58ce785; test-only, no release.
