# Plan 00006: Code Mode on every restore

**Status**: Complete
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

Issue 152: a session whose environment enables Code Mode must start and restart with nobody there
to answer its confirmation screen. Two of the issue's three parts are on main already: ccy records
Claude Code's acceptance before claude starts (`internal/ccystart/codemode.go`, 7cd9776), and a
pane still at the confirmation is reported by name and version (3faa3ed, `screen.AtCodeModeConfirmation`).
This plan is the third: the restore. A session started in Code Mode resumes only with Code Mode on,
and a restore relaunches the launcher with the recorded arguments in an environment of its own
(the boot's restore unit), so the variable the person had in their shell is gone, and the
launcher never handed it to the container anyway.

## Goals

- The launcher hands `CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1` to the container when the session
  enables Code Mode, by `--code-mode` or by the variable in its own environment.
- A session started in Code Mode records `--code-mode` with its other arguments, and every
  restore replays it.
- A launch without Code Mode is unchanged, argument for argument.

## Non-Goals

- A new key in the registry record: the record format is shared by the bash and Go readers, and a
  replayed flag needs no new key. Old records stay readable and mean Code Mode off.
- The acceptance of the confirmation and its detection: delivered.

## Decisions

- The record carries the choice as a replayed launcher flag, `--code-mode`, the way it carries
  `--no-ssh` and `--github-443`; the flag lists of the launcher and of the Go registry are one
  list, held by an existing parity test.
- The launcher forwards the variable by name only when set, so a launch without it has the same
  container command as before.

## Tasks

### Phase 1: the flag

- [x] ✅ **Task 1.1**: Detector first: a restore of a record made under Code Mode must carry the
  flag, and the launcher must hand the variable to the container; red on main.
- [x] ✅ **Task 1.2**: `--code-mode` in the launcher, its help, the replay lists (bash and Go), and
  the recording of it when the variable is set at a tmux session's creation.
- [x] ✅ **Task 1.3**: Docs and changelog; the version bump the image-version-bump rule asks for.

### Phase 2: ship

- [x] ✅ **Task 2.1**: Gate, CI green, main fast-forward, signed tag, release verified.

## Success Criteria

- [x] A Code Mode session's record replays `--code-mode`, and the container gets the variable.
- [x] No launch without Code Mode changes its container command.
- [x] The acceptance run on a real Code Mode seat is still owed and named as such (issue 152
  stays open for it).

## Delivery & Milestones

- Delivered in v0.1.8 (5dc010e), whose checksums and signature verify.
