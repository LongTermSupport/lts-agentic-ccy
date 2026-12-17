# Plan 00018: liaison seat read only

**Status**: In Progress
**Created**: 2026-12-16
**Owner**: dev
**Priority**: Medium

## Overview

A teamchat liaison seat reads the questions room and shows a human what is in it; it never
writes. The teamchat launch contract (its `docs/liaison.md`, item 6) puts that wall in the
launcher, not in the seat's good behaviour: the seat's code checkout is mounted read-only, and no
forge or other write credential is in the seat. The seat's own tool guard denies edits and git
writes, but a seat that held a credential could still use it from outside the guard. The contract
says the launcher is what proves it, by showing a write fail and no credential present (issue 203).

ccy has no notion of a liaison yet. The seat's duty is in its declaration (teamchat's `duty`
package already has `Liaison`, and `ccy-teams`'s launch path reads each seat's duty), but the
interactive container launch is still the bash launcher, which builds the `/workspace` mount and
passes the credentials, and which may not grow (CLAUDE.md, "Tooling is Go"). Where the read-only
mount and the credential removal are decided without growing the bash is this plan's first
question.

## Goals

- A liaison seat's launch mounts its checkout read-only and passes no forge credential, no SSH
  key or agent, and no other write credential.
- A proof shows a write into the checkout failing and no write credential in the seat's
  environment or mounts, and it runs in CI or is marked a real-host check with its reason.
- Unit tests through the launcher's fakes cover the mount mode and the absence of credentials.
- Every other seat's launch is byte for byte what it was (the launch goldens do not change).

## Non-Goals

- The liaison's tool guard, skill and wake rule: teamchat's.
- A liaison that is a host seat: teamchat refuses it at declaration.

## Tasks

### Phase 1: Design

- [x] ✅ **Task 1.1**: Settle where a liaison's launch differs without growing the bash: read how
  the seat's duty reaches the launch (`teamchatlaunch`, the launcher's mount and credential
  lines), and write the choice and the alternatives in a journal entry. The coordinator is told
  the choice before code starts.

### Phase 2: Build, test first

- [x] ✅ **Task 2.1**: A launch of a seat whose duty is liaison mounts the checkout read-only,
  proven red on the current launch first.
- [x] ✅ **Task 2.2**: The same launch passes none of the credentials a worker's launch passes.
- [x] ✅ **Task 2.3**: The proof: a write into the checkout fails and no credential is present,
  run in CI or marked a real-host check with its reason.

### Phase 3: Ship

- [x] ✅ **Task 3.1**: Docs and changelog, versions bumped together if the image or launcher
  changes; gate, independent review, landing, release in the next user-facing tag, issue 203
  commented. Released in v0.1.44 (landing merge 1899d75, tag on 21aac24); the issue stays open
  for Task 3.2.
- [ ] 🔄 **Task 3.2**: The real-host proof. On a host with a rootless engine and ccy's agents
  slice, in a checkout of the release tag after one launch has rebuilt the image:
  `CCY_SEATWALL_PROOF_IMAGE=claude-yolo:latest go test ./internal/seatwall/ -run TestRealEngine -v -count=1`
  passes with no skip. No liaison seat is launched before it does. Then issue 203 is closed and
  this plan completed.

## Success Criteria

- [ ] A liaison seat starts with its checkout read-only and no write credential, shown by a
  failing write and an empty credential check.
- [ ] No other launch changes.
- [x] The Go gate passes and CI is green on the landing merge.

## Delivery & Milestones

- Issue 203; the contract is teamchat's `docs/liaison.md`, item 6.
