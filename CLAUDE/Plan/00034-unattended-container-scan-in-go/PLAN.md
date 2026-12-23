# Plan 00034: unattended container scan in go

**Status**: In Progress
**Owner**: dev
**Priority**: Medium

## Overview

Issue 233: the launcher judged whether a container still had its terminal by matching
`<engine> run ... --name <container>` against process command lines. A container attached any
other way (`start --attach`, `attach`) was listed as orphaned and offered for stopping.

The scan moves to Go, `claude-yolo --list-unattended`, which reads the process table and parses
each client spelling with `internal/sessprobe`, the reader the sessions picker uses. The bash
scan and the status column of `ccy --top` both ask it.

## Goals

- A live container is never listed as orphaned, however its client was started.
- A scan that cannot look fails with its cause.
- The class is blocked: `ccy-bash-process-found-by-command-line`
  ([its page](../../../docs/defences/ccy-bash-process-found-by-command-line.md)).

## Non-Goals

- The menus around the scan: they stay in bash and shrink.

## Tasks

- [x] ✅ **Task 1**: The rule, red on the one instance in the tree.
- [x] ✅ **Task 2**: `--list-unattended`, its tests, and the bash asking it.
- [ ] ⬜ **Task 3**: Gate, review, landing.

## Success Criteria

- [ ] Each client spelling keeps its container off the list, by test.
- [ ] No `pgrep -f` or `pkill -f` is left in the repository's shell.
