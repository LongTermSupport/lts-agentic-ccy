# Plan 00051: set-going's build wait is each session's own

**Status**: Complete (89b6b3f28)
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issue 224. Its asked changes are in ccy 0.1.62:

- `set-going` waits out an image build: `TestSetGoingWaitsOutASlowImageBuildAndSetsTheSessionGoing`
  (the test with a slow build) and `TestSetGoingGivesUpOnAnImageBuildThatNeverEnds`.
- `verify-restore` reads the pane again for a session `set-going` gave up on: the cases named
  "gave up on ..." in `TestVerdictGoldenCases`.

Two limits recorded on the issue are left. One deadline serves the whole run, so a session at a
build moves it for every other session still pending. And a build is recognised by words the
launcher prints, with nothing holding the two together: the patterns in
`internal/screen/imagebuild.go` are tested against text written in the test.

## Goals

- Each pending session has its own deadline. A build moves only the deadline of the session that
  shows it, to at most six times the wait (`buildWaitFactor`); a session whose build never ends is
  given up at that bound and says so.
- A test fails when the launcher runs an image build that `set-going` would not recognise.

## Non-Goals

- Waiting on the build's lock or process instead of reading the pane.
- What `verify-restore` reports for a given-up session that shows work.
- Podman's own build lines, which are not in this repository.

## Tasks

### Phase 1: a deadline per session

- [x] ✅ **Task 1.1**: red test: two pending sessions, one at a build and one whose prompt never
  draws; the second is given up at the wait, while the first is waited on to its own bound of six
  times the wait and no further.
- [x] ✅ **Task 1.2**: the run keeps each session's deadline; a session past its own is given up,
  with the reason and the seconds it was waited on, and the run goes on for the rest.

### Phase 2: the wording is held

The rule is structural, so that the test holds no second list of the launcher's wording.

The bash is read with `mvdan.cc/sh`, a dependency the `qa` module already has. The `qa` module
does not import the program's packages, so the two halves meet at one generated file,
`internal/screen/testdata/build-announcements.txt`.

- [x] ✅ **Task 2.1**: a `qa` test parses the launcher's bash sources and finds every image build,
  which is every `build` run through `container_cmd`, `podman`, `docker` or `buildah`, directly or
  written into a command array; a build run through a variable or another builder is not seen. It
  takes the line printed just before each, in the same block. A build with no such line fails,
  and so does a construct the test cannot read.
- [x] ✅ **Task 2.2**: the same test takes every print in the lock library's function that reports
  a wait, and one it cannot read as a literal fails. The test fails when the file differs from
  what it read, and a test in `internal/screen` asks `AtImageBuild` of each line in the file.
- [x] ✅ **Task 2.3**: plant a fault of each kind and see it fail: a reworded line, a new build
  command in another function with no announcement, a new print in the wait report.

### Phase 3: landing

- [x] ✅ **Task 3.1**: versions and changelog, scoped checks, the gate, the landing.
- [x] ✅ **Task 3.2**: a comment on issue 224 naming each asked change and the test that holds it.

## Success Criteria

- [x] The red test of Task 1.1 passes and the existing build-wait tests pass unchanged.
- [x] The wording test fails on each planted fault and passes on the launcher as it is.

## Delivery & Milestones

- Delivered before this plan: ccy 0.1.62.
- Delivered in 89b6b3f28 and released as v0.1.102.
