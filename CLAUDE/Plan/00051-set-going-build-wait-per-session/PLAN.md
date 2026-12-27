# Plan 00051: set-going's build wait is each session's own

**Status**: Not Started (waits on both readers' YES to this plan)
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

Issue 224. `ccy-sessions set-going` already waits out an image build, and `verify-restore` already
reads the pane again for a session it gave up on (ccy 0.1.62). Two limits recorded on the issue
are left, and this plan is about those two.

One deadline serves the whole run, so a session at a build moves it for every other session still
pending. And the build is recognised by words the launcher prints, with nothing holding the two
together: the patterns in `internal/screen/imagebuild.go` are tested against text written in the
test.

## Goals

- Each pending session has its own deadline. A build moves only the deadline of the session that
  shows it, to at most `buildWaitFactor` times the wait.
- A test fails when a build announcement or a lock-wait line in the launcher's source is one the
  patterns do not recognise.

## Non-Goals

- Waiting on the build's lock or process instead of reading the pane.
- What `verify-restore` reports for a given-up session that shows work.
- Podman's own build lines, which are not in this repository.

## Tasks

### Phase 1: a deadline per session

- [ ] ⬜ **Task 1.1**: red test: two pending sessions, one at a build and one whose prompt never
  draws; the second is given up at the wait, while the first is still waited on.
- [ ] ⬜ **Task 1.2**: the run keeps each session's deadline; a session past its own is left alone,
  with the reason and the seconds it was waited on, and the run goes on for the rest.

### Phase 2: the wording is held

- [ ] ⬜ **Task 2.1**: a test that reads the launcher's and `lib/image-build-lock.bash`'s
  announcement lines from source and asks `AtImageBuild` of each; prove it fails on a reworded
  line.

### Phase 3: landing

- [ ] ⬜ **Task 3.1**: versions and changelog, scoped checks, the gate, both readers, the landing.
- [ ] ⬜ **Task 3.2**: a comment on issue 224 naming each asked change and the test that holds it.

## Success Criteria

- [ ] The red test of Task 1.1 passes and the existing build-wait tests pass unchanged.
- [ ] The wording test fails on a reworded announcement and passes on the launcher as it is.

## Delivery & Milestones

- Delivered before this plan: ccy 0.1.62.
