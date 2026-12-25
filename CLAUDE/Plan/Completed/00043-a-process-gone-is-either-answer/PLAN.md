# Plan 00043: a process gone is either answer

**Status**: Complete (d1cac2acc)
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

A read of a process-table entry answers "file not found" or "no such process" when the process is
gone. A reader that takes only the first treats a process that has just ended as a failure
(issue 326). This plan fixes the class: every per-process read takes both answers as gone.

## Goals

- Every per-process read, in Go and in Python, treats both answers as the process being gone.
- A blocking check keeps a new read from taking only one of them.

## Non-Goals

- Machine-wide entries such as `meminfo`, which belong to no process.

## Tasks

### Phase 1: prove and find

- [x] ✅ **Task 1.1**: a test that gives the ssh-agent filter's read the second answer; red before the fix
- [x] ✅ **Task 1.2**: per-process reads listed. The Go reads of the launcher, the session probe and the
  name claim took both; the Lightning reads through a filesystem value, the pidfd signaller and the
  filter took only "file not found"

### Phase 2: the check, then the fix

- [x] ✅ **Task 2.1**: one owning package, `internal/procfs`, and the rule `project_proc_root`, which
  flags the process table's root written anywhere else in Go
- [x] ✅ **Task 2.2**: every place the rule found reads through the package; the rule is blocking.
  The rule does not see a Python read, nor a root that arrives at run time and is read with `os`;
  the one Python read is held by the test of task 1.1

## Success Criteria

- [x] The test of task 1.1 is green, the check is blocking, and the gate and CI pass
- [x] An independent reader has read the change

## Delivery & Milestones

- Landed in d1cac2acc (pull request 328), released in v0.1.88.
