# Plan 00022: release links every required value

**Status**: Complete (delivered in merge commit 05586e099, released as v0.1.48)
**Created**: 2026-12-17
**Owner**: dev
**Priority**: Medium

## Overview

A value a command needs at run time, set only by a link flag (`-ldflags -X`), that the release
build does not link, ships empty (issue 214). `ccc` declares `RequiredVersion` as set by the play
with `-X`, and refuses every run when it is empty; the release workflow linked only
`version.release`, so the released `ccc` could never run once switched on, and re-running the
installing play cannot fix a release asset.

The fix follows Defence Before Fix: a test over the commands and the release workflow, proven red
on `RequiredVersion`, a sweep for any other such value (none), then the link, read from the
release's own launcher `REQUIRED_CONTAINER_VERSION` so one release carries a matching launcher and
`ccc`.

## Goals

- A test fails when a `main` package documents a string as set with `-X` and `release.yml` does not
  link `main.<Name>=`; red on the current workflow.
- The release build links `-X main.RequiredVersion` for `ccc` from the launcher's
  `REQUIRED_CONTAINER_VERSION`, and fails the release when the launcher declares none.
- A built `ccc` holds the version (shown by building with and without the flag).

## Non-Goals

- Turning `ccc` on (the owner's decision, issue 452 of the installing repository).

## Tasks

### Phase 1: Test first, then the link

- [x] ✅ **Task 1.1**: `cmd/linkedvalues_test.go`, proven red on `RequiredVersion`.
- [x] ✅ **Task 1.2**: Sweep: `RequiredVersion` is the only value set only by a link flag.
- [x] ✅ **Task 1.3**: The link in `.github/workflows/release.yml`; a `ccc` built with the flag holds
  the version and one without does not.

### Phase 2: Ship

- [x] ✅ **Task 2.1**: Changelog and version bump, the Go gate, an independent review, landing and
  the release, then issue 214 commented and closed and the installing worker told the tag.

## Success Criteria

- [x] The test is red on the original workflow and green after the link.
- [x] The Go gate passes and CI is green on the landing merge.
- [x] The released `ccc` carries the launcher's image version (both architectures, checked against
  the signed checksums).

## Delivery & Milestones

- Issue 214.
