# Plan 00020: ccc git confinement

**Status**: Complete (delivered in merge commit 2ee5814, released as v0.1.45)
**Created**: 2026-12-17
**Owner**: dev
**Priority**: High

## Overview

`ccc` mounts the working folder read-write into the agent's container, `.git` included, and runs git
on the host before and after each session (`internal/ccc/folder.go`, `app.go`, through
`internal/ccygit`, the Go kit's `gitx`). A session that rewrites that `.git` could make the host's
next git command run the session's code (a hook, `core.fsmonitor`, `core.sshCommand`, `core.pager`),
or commit another folder (`core.worktree`, a gitfile). Issue 213.

The kit's `gitx` already hardens every git it runs: `GIT_DIR` and `GIT_WORK_TREE` pinned per command,
`core.hooksPath` to `/dev/null`, the program-starting keys neutralised, a `.git` holding a
`commondir` or other redirect refused, and a config naming a filter, diff or merge program refused.
Its own comments name the residual: the session can change the config between gitx's check and git's
read. Two things are not yet shown or done here: that the whole path, through `ccc`'s snapshot, is
held against a planted hook, fsmonitor, `core.worktree` and gitfile with a real git, and that the
session's `.git` is read-only, which removes the residual rather than narrowing it.

## Goals

- A real-git test through `ccc`'s own folder preparation and snapshot proves a planted hook,
  `core.fsmonitor`, `core.worktree` and gitfile in the folder's `.git` neither run code nor commit
  another folder.
- The session mounts the folder's `.git` read-only over itself, after the folder's own mount, so
  the session cannot rewrite the config, hooks or `info/attributes` that the host's git reads.
- The class is held by a detector: a session mount that leaves a host-read `.git` writable is a
  QA failure (Defence Before Fix), or the plan says plainly that no detector can express it.
- The release that carries the fix says plainly that it fixes issue 213.

## Non-Goals

- Changing the Go kit's `gitx` (a change there is the kit owner's, raised as an issue).
- `ccy`'s own launcher mounts, which are a different surface.

## Tasks

### Phase 1: Prove or disprove

- [x] ✅ **Task 1.1**: Real-git tests through `prepareFolder` and `snapshot`
  (`internal/ccc/gitconfine_test.go`): one test per plant, each with a control showing the plant
  runs under a plain git, and the protected run must succeed and commit the session's work. Green
  for hooks, `core.hooksPath`, `core.fsmonitor` and a `core.worktree` naming another folder;
  `core.sshCommand` and a gitfile naming another repository are refused, asserted by error
  identity. `core.pager` and `core.editor` are left out: git starts them only on a terminal, so no
  control can show them running. The first version of this test passed vacuously (the sshCommand
  refusal hid the other plants); the independent review found it and the test was rebuilt. The kit's
  `InitRepo` on a folder with no `.git` failed under git 2.47; the kit fixed it in v0.6.1.

### Phase 2: Close the residual, test first

- [x] ✅ **Task 2.1**: Detector first: a test of the session's podman argv that fails when the
  folder is mounted with no read-only `.git` after it, proven red on the unchanged code
  (`internal/ccc/gitmount_test.go`). No `go/analysis` rule can express this: the mount list is
  data inside one function, so the test of that function's output is the detector.
- [x] ✅ **Task 2.2**: `sessionArgs` binds `<folder>/.git` read-only after the folder's own mount
  (`internal/ccc/run.go`); the pinned argv test names it.

### Phase 3: Ship

- [x] ✅ **Task 3.1**: Gate, an independent security-focused review, landing, a release whose
  notes say it fixes issue 213, issue 213 commented and closed, fedora-desktop's seats told. The
  review (`subagent-reports/261217-security-review-ccc-git.md`) found no way to run session code or
  read outside the folder through `ccc`'s git; its findings on the tests, a `.git` that is a link
  or file, the guide text and privilege flags were fixed, and nested repositories went to the kit
  (v0.6.2, taken). Released as v0.1.45.

## Success Criteria

- [x] The real-git tests pass; the `.git` refusal and the argv bind were shown red before the fix.
- [x] The session's `.git` is read-only, shown by a test of the podman argv.
- [x] Go gate passes and CI is green; the release note names issue 213.

Open outside this plan: a write to `.git` failing inside a real container under podman. It is a
one-line host command, sent to the coordinator to join the host-seat check; this host has no podman.

## Delivery & Milestones

- Plan created on `ci/ccc-git-confine`; issue 207's branch parked at its pushed tip for this.
