# Plan 00038: move qa packages to kit v090

**Status**: Complete (ac26325ee)
**Created**: 2026-12-24
**Owner**: dev
**Priority**: Medium

## Overview

The `qa` module carries its own copies of four packages that the Go kit publishes from v0.9.0 as
`qakit/proc`, `qakit/cmdmain`, `qakit/cmdmaintest` and `qakit/discovery`: `qa/internal/proc`,
`qa/internal/cmdmain`, `qa/internal/cmdmaintest` and `qa/discovery`. `qa/go.mod` requires the kit at
v0.8.0. The copies are replaced by the kit's packages and deleted.

The four move in one branch. They import each other, so a half move mixes the old `proc` types with
the kit's and does not compile. The copies are not identical to what the kit publishes, so each
difference is read before the import paths change. The kit's `ADOPTION.md` (its Plan 00003) gives
the steps.

The version to pin is v0.13.0, not the v0.9.0 the folder is named for. It holds the
`Result.CutShort()` that v0.12.0 added; the other rows of the table below stay as small helpers
here. Its `discovery`, as in v0.11.0, refuses a root below its checkout's top level.

## Goals

- `qa` requires kit v0.13.0 and imports the four packages from `qakit/`; the four copies are gone.
- Every project rule that names a copy's path still fires, shown by a red fixture at the kit path.

## Non-Goals

- The root module's kit requirement, which is not the `qa` module's.
- New behaviour in the QA gate.

## What the copies have that kit v0.9.0 does not

| Copy          | Missing from the kit                         | Used by                                         | Pinned by           |
| ------------- | -------------------------------------------- | ----------------------------------------------- | ------------------- |
| `proc`        | `Result.CutShort()`                          | 4 callers; the `runcutshort` rule's fix text    | a `proc` test       |
| `cmdmain`     | `AnswersVersion` and the linked `release`    | 6 callers; `release.yml` links the tag into it  | `version_test.go`   |
| `cmdmaintest` | `Exit` and `LeaveAProcess`                   | tests; `Child` returns `proc.Result` in the kit | the package's test  |
| `discovery`   | `--trees FILE` (the kit has `Env.TreesFile`) | `qa/lxcattach`, `qa-lxc-attach-streams`         | two `--trees` tests |

Behaviour that changes: the kit's `proc` ends a command's whole tree at a timeout, not only its
process group, and reports as left over a child still in the group even if it holds no pipe. No
test here pins the narrower behaviour. The kit's `ReplaceFile` also syncs before it renames.

## Tasks

### Phase 1: settle what the kit lacks

- [x] ✅ **Task 1.1**: diff each copy against the kit's package (the table above).
- [x] ✅ **Task 1.2**: agreed with the kit's maintainer: the kit takes `CutShort` in v0.12.0; the
  version answer, `Exit`, `LeaveAProcess` and `--trees` stay here.

### Phase 2: move, on one branch

- [x] ✅ **Task 2.1**: require kit v0.13.0.
- [x] ✅ **Task 2.2**: move `proc`. `qa/rules/owners.go` and the `runcutshort` fixtures name the
  kit's path; the rule's test was red on the kit path before the owner row moved.
- [x] ✅ **Task 2.3**: move `cmdmain` and `cmdmaintest`. `qa/internal/cmdmain` keeps only the
  version answer, at the path the release links into; `LeaveAProcess` is `qa/internal/leftprocess`.
- [x] ✅ **Task 2.4**: move `discovery`. `qa/discovery` keeps only the tests over real work trees.
  No gate here gives it a root below a checkout's top level.
- [x] ✅ **Task 2.5**: delete the copies, and `qa/internal/testchild`, which only `proc` used.

Two things are narrower than before. `qa-lxc-attach-streams --trees` refuses a table outside its
root, because the kit's discovery reads the table from the root's own tree. The kit's
`cmdmaintest.Child` does not fail a child that was cut short. The next release note says that a
table outside the root is refused.

`qa/internal/leftprocess` goes if the kit takes `LeaveAProcess`.

## Success Criteria

- [x] No file under `qa/` imports the copies; what stays local is what the kit lacks.
- [x] The Go gate and CI pass on the branch.

## Delivery & Milestones

- Delivered to `main` in ac26325ee.
