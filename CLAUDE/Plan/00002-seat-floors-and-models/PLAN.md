# Plan 00002: seat floors and models

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

teamchat v0.1.9 lets a team declare the least model each role may run (`policy.floors`) and the
model and effort each seat runs (`models`), and `teamchat run` enforces them when the launcher
passes `--role`, `--floor` and `--floor-effort` on the launch line (issue 158). This plan is the
launcher's half: read what the declaration says for the seats a session holds, pass it, put the
seat's own model and effort on claude's command line, and treat a refused start as a seat that
does not start. Everything is optional: a team with no `policy` and no `models` launches exactly
as before.

## Goals

- A seat whose role has an effective floor starts with `--role`, `--floor` and `--floor-effort`.
- A seat with a declared model and effort starts claude with `--model` and `--effort`.
- A refused start is reported with teamchat's own reason and is never retried without the flags.
- A launch with no policy and no models is byte for byte today's launch (the parity tests).

## Non-Goals

- Reading or writing the declaration's policy: teamchat owns the format and the refusal of a seat
  below its floor when the declaration is read.
- Choosing floors or models for any team.

## Decisions

- Source: `teamchat-admin team policy --team <team>` on the host prints the effective floor of
  every role (declared or default) and each seat's role, so ccy never re-derives defaults. The
  host launcher reads it, and a seat's model and effort come from the declaration's `models`.
- Hand-off into the container: the host writes a ccy-owned `launch-policy.json` beside
  `desired.json` in the membership directory (teamchat's `desired.json` format is not ours to
  extend); `ccy-start-claude` reads it when it builds the `teamchat run` line.
- A session holding seats of several roles or floors has no single role: the launch is refused
  with a message naming the seats, never narrowed to one of them.

## Tasks

### Phase 1: the pins

- [x] ✅ **Task 1.1**: Require teamchat v0.1.9 in `go.mod` and the image (Dockerfile version,
  both sha256 values and the commit), after checking its checksums and signature.
  - Acceptance: the pin tests pass and `teamchat run --help` of the pinned binary lists `--role`.

### Phase 2: read the policy on the host

- [ ] ⬜ **Task 2.1**: A package that runs `teamchat-admin team policy` through the runner seam,
  parses its lines, and answers the role, effective floor and declared model and effort of a seat.
  - Acceptance: table tests over the documented output, including a team with no policy.

### Phase 3: pass it on

- [ ] ⬜ **Task 3.1**: The host writes `launch-policy.json`; `ccy-start-claude` reads it and adds
  the three flags after `--kind` and `--model` and `--effort` to claude's arguments.
  - Acceptance: with no policy the argv equals today's, proven by the existing parity tests.
- [ ] ⬜ **Task 3.2**: The host seats (`teamchatlaunch`) build the same flags.
- [ ] ⬜ **Task 3.3**: A refused start is a start that did not happen: its exit and stderr reach
  the person, and nothing retries without the flags.

### Phase 4: ship

- [ ] ⬜ **Task 4.1**: Docs, the version bump the image-version-bump rule asks for, release.

## Success Criteria

- [ ] A team with a floor and models launches its seats with the flags, and one below the floor is
  refused by teamchat with its reason shown.
- [ ] A team with neither launches unchanged.

## Delivery & Milestones

- Not delivered yet.
