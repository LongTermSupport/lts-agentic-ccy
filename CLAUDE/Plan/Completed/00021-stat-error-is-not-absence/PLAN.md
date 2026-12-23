# Plan 00021: stat error is not absence

**Status**: Complete (delivered in merge commit f0a995f, released as v0.1.47)
**Created**: 2026-12-17
**Owner**: dev
**Priority**: Low

## Overview

A `Lstat` or `Stat` whose error is read only as `err != nil`, to mean "the file is not there", is a
class of defect (issue 212). Only `fs.ErrNotExist` (and, for a path through a plain file,
`ENOTDIR`) means absent; a permission error, a link loop or an I/O error is a failure to look, and
must be returned with the path. The code that reads it the other way goes on as if the file were
absent and says nothing. The one instance found is the CI path's image choice
(`internal/ccylaunch/ci.go`): a project Dockerfile it cannot look at runs the job on the stock
image with no word of it.

The fix follows Defence Before Fix: a `go/analysis` rule in `qa/rules` first, proven red on
`ci.go`, then a sweep of the repository with it and a fix of every instance, then the rule made
blocking in QA, and only then the original fix, test first.

## Goals

- A rule `project_stat_error_is_absence` flags an `os.Stat`, `os.Lstat`, `(*os.Root).Stat` or
  `(*os.Root).Lstat` (and `fs.Stat`) whose error is only compared with nil or discarded, never
  returned, wrapped, passed to a function or tested for absence; red on `ci.go`.
- Every instance the sweep finds is fixed (the error returned with the path), none excepted.
- The rule is blocking in the project's QA, with its docs page stating the correct construction.
- The CI image choice returns an error naming the path when the project Dockerfile cannot be
  looked at, shown by a test with a self-pointing symlink above `.claude/ccy`.

## Non-Goals

- Changing a call that already tests absence with `errors.Is(err, fs.ErrNotExist)`,
  `os.IsNotExist` or the `exists` helpers.
- Test files (a test plants the failures).

## Tasks

### Phase 1: The detector, red first

- [x] ✅ **Task 1.1**: An `analysistest` fixture of the class (good and bad calls) and the
  analyzer in `qa/rules`, registered in the driver; the fixture proves it red on the bad forms.
- [x] ✅ **Task 1.2**: Run it over the repository and record what it finds, `ci.go` included.

### Phase 2: Sweep, then block

- [x] ✅ **Task 2.1**: Fix every instance the sweep finds, the error returned with the path, each
  with a test.
- [x] ✅ **Task 2.2**: The rule is blocking in QA (wired and passing in the gate), with its page.

### Phase 3: The original fix and ship

- [x] ✅ **Task 3.1**: `ci.go`'s image choice returns an error naming the path, test first.
- [x] ✅ **Task 3.2**: Gate, an independent review, landing, release, issue 212 commented and
  closed.

## Success Criteria

- [x] The detector is red on the original code and green after the sweep.
- [x] A CI job in a checkout it cannot look into fails naming the path.
- [x] The Go gate passes and CI is green on the landing merge.

## Delivery & Milestones

- Issue 212.
