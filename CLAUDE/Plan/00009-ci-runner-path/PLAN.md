# Plan 00009: ci runner path

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

A CI job cannot run ccy: the launcher assumes a person at a terminal (issue 138). The settled
specification is fedora-desktop Plan 00068 (background only). This plan builds the
non-interactive path in the Go front (`internal/ccylaunch`), on the existing seams (engine,
limits, rootless gate), and leaves the bash launcher byte-identical: CLAUDE.md says the bash
launcher never grows, and the parity goldens then prove the desktop launch is not regressed.

One variable, `CCY_NON_INTERACTIVE`, announces the path. It is read at one chokepoint (the front's
`ownFlag`), never by a terminal test. Every input the desktop path would ask a person for is a
declared input here, and a missing or wrong one is a fail-fast exit naming it: 64 (usage) for a
wrong argument, 78 (config) for a missing or wrong declared input. Both exist only on this path;
no existing exit is renumbered. The container's exit status is ccy's exit status.

## Goals

- `ccy` under `CCY_NON_INTERACTIVE=1` runs one headless job, fixed flag set (no GPU device,
  `-i` never `-it`, no internet preflight, no GUI or SSH mounts), asks nothing.
- A declared tool surface per job class, one table feeding the flag string, the startup
  assertions and the docs.
- Compose services and networking as a capability of the path, without the negotiation.
- The live acceptance command and pass criterion written on the issue.

## Non-Goals

- Choosing a token's scopes: the caller supplies the token.
- Sourcing `ccy.env`, or keeping the `/root/.claude` link, on this path.
- Building or rebuilding the project image: the path runs an image that exists.
- An MCP server implementation: only the flag passthrough and the strict config.
- Running the live acceptance: no engine and no CI runner exist where this is built.

## Tasks

### Phase 1: the path and its tool surface

- [x] ✅ **Task 1.1**: the engine verb that runs a container streaming and returns its exit
  status, behind the rootless gate (test first).
- [x] ✅ **Task 1.2**: the tool-surface table (class A, class B), the flag string and the four
  assertions, each shown able to fail.
- [x] ✅ **Task 1.3**: the non-interactive front path: declared inputs, fail-fast 64 and 78, the
  fixed flag set, the exit status passed through, no `.last-launch.conf`, a caller's container
  name never removed.
- [x] ✅ **Task 1.4**: docs (docs/ci-runner.md); no CCY_VERSION bump: the image-version rule
  passes, nothing under the image paths changed.

### Phase 2: compose and networking

- [x] ✅ **Task 2.1**: the project declares its services under `.claude/ccy/`; the path starts
  them compose-first, knows the network before the run, tears down only what it started, and a
  teardown failure never masks the job's status.

### Phase 3: acceptance

- [ ] 🔄 **Task 3.1**: the exact host command and pass criterion on issue 138 (owed: the live
  run needs an engine and a CI runner). Blocked, and nothing in this repository clears it: the run
  needs a host with a rootless engine and a CI runner, which a colleague holds, and its main run
  needs the token supplied without this seat reading it. Every other task is done and released.

## Success Criteria

- [ ] The desktop launch is unchanged: the parity goldens pass, the bash launcher is untouched.
- [ ] Every fail-fast branch has a test that fails when the branch is removed.
- [ ] Issue 138 stays open with the live acceptance named as owed.

## Delivery & Milestones

- Delivery commits are recorded in the journal.
