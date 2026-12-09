# Plan 00003: session token failover

**Status**: Complete
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

Issue 149: the Go port of the infrastructure repository's bash `ccy-session-token-failover`, built
here as `_ccy-session-token-failover`. It keeps every declared ccy session, and every session's
restore record, on a token its declaration permits that has usage left, and it never reads a
token's value. Machines still run the bash tool, so both share state and run in turn during the
hand-over (contracts C1 to C4 of the spec: state files, inputs, `--usage-verdicts` output, run
output).

The spec is SPEC-ccy-session-token-failover.md of fedora-desktop's Plan 00280 at commit
346838e21: 24 expectations (E1 to E24) each held by a Go test whose comment names its number.
The bash prototype is not readable from here, so the spec and its test drafts are the whole
requirements source.

## Goals

- Every expectation E1 to E24 has a Go test, red before its code.
- Every external effect (`ccy`, `podman`, `tmux`, `systemctl`, `ccy-sessions`, the clock, sleeping,
  randomness, signals) goes through a seam with a fake; state files use real temporary directories.
- The command builds for both architectures and ships in the release like its siblings.

## Non-Goals

- Retiring the bash tool: both run during the hand-over.
- Reading a token's value, ever.

## Decisions

- Command directory: Go ignores directories starting with an underscore, so the command lives in
  `cmd/ccy-session-token-failover` until issue 96's prefix rename is made for every command at once.
- The spec's dry run (E16, E21, E22 say a dry run records nothing and prints WOULD- states) is
  `--dry-run`, and `-n` for short.
- The drafts' helper packages (`registry.ProjectName`, `sessprobe.LabelValues`,
  `tmuxccy.Born`, `systemd.StartUser`) are ported with their tests, since this repository did not
  carry them.

## Tasks

### Phase 1: the helpers the spec departs onto

- [x] ✅ **Task 1.1**: `registry.ProjectName`, `sessprobe.LabelValues`, `tmuxccy.Born`,
  `systemd.StartUser`, each with its test.

### Phase 2: inputs and the usage report

- [x] ✅ **Task 2.1**: The usage report judged against a ceiling (E7 to E9).
- [x] ✅ **Task 2.2**: Evidence, token lists and declarations (E6, E10, E23).

### Phase 3: command line and state

- [x] ✅ **Task 3.1**: Command line, help, environment (E1 to E6) and the verdict and screen-state modes (E3, E4).
- [x] ✅ **Task 3.2**: The state directory and its lock (C1).

### Phase 4: judging and acting

- [x] ✅ **Task 4.1**: A running session: evidence, token, next token (E10 to E14).
- [x] ✅ **Task 4.2**: Refusals, cooldown and the move (E15 to E19).
- [x] ✅ **Task 4.3**: A record, a lost record and the exit status (E20 to E24).

### Phase 5: the command

- [x] ✅ **Task 5.1**: `cmd/ccy-session-token-failover`, its documentation and the release check.

## Success Criteria

- [x] E1 to E24 each have a named, passing test.
- [x] The gate passes and CI is green on the delivery commit.

## Delivery & Milestones

- Delivered in v0.1.7 (f310211): the command, its packages and the 0.1.7 launcher version. The
  work was built as 1984a49, 615340b and 7f59b1f, then landed on main as a linear copy because
  main takes no merge commits.
