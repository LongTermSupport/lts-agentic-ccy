# Plan 00004: port Plan 286's ccy changes

**Status**: Complete (delivered in v0.1.6, a74a9b7)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

fedora-desktop's Plan 00286 gave machine-only commands a `_<family>-` prefix and changed ccy
accordingly. Hosts are about to install this repository's signed release instead of fedora-desktop's
copy of ccy, so ccy changes made there reach no host after that. This plan ports the ccy half of
Plan 00286 here and ships it as v0.1.6. Source: fedora-desktop branch `ci/plan286-land`, tip
78da0648c.

## Goals

- The launcher, its libs and the entrypoint call `_ccy-network-policy`, `_ccy-token-usable` and
  `_ccy-start-claude`, and the image installs the last under that name.
- `ccy --network-policy-file` prints the checkout's network policy file; `_ccy-network-policy`
  loses `where`.
- The parity goldens and scenarios move with the renames.
- A test holds the class: every `_ccy-` command the launcher files name is built by a `cmd/ccy-`
  directory of the release.

## Non-Goals

- fedora-desktop-only parts of the diff: the command class table and its gate (`qa/commandclass`,
  `qa/gates`, `qa/rules`), the speech-to-text, git and prompt helpers, `src-go/CLAUDE.md`.
- `_ccy-session-token-failover` (Plan 00003).
- fedora-desktop's version numbers: this release is 0.1.6, its container version 2.84.709.

## Decisions

- A `cmd/` directory cannot start with `_` (the go tool skips it), so the binaries stay
  `ccy-network-policy` and `ccy-token-usable` in the release; installing them as `_ccy-...` is the
  installer's step. The image's builder output is renamed in the Dockerfile.
- This repository's `REQUIRED_CONTAINER_VERSION` and the Dockerfile label are this repository's own
  counter (2.84.708 before): both move to 2.84.709, not fedora-desktop's 2.84.711.

## Tasks

### Phase 1: port

- [x] ✅ **Task 1.1**: Apply the launcher, libs, entrypoint, Dockerfile and Go changes with the
  fedora-desktop-only parts left out.
- [x] ✅ **Task 1.2**: The test that every `_ccy-` name has a `cmd/ccy-` directory.
- [x] ✅ **Task 1.3**: docs/ccy.md and docs/ccy-changelog.md.

### Phase 2: ship

- [x] ✅ **Task 2.1**: Gate, CI green, main fast-forward, signed tag v0.1.6, release verified.

## Success Criteria

- [x] CI green on the commit v0.1.6 names.
- [x] The release's checksums and signature verify, and its tarball's VERSION is 0.1.6.

## Delivery & Milestones

- Delivered in v0.1.6 (a74a9b7; the port is f35a9b7, the launcher help column fix a74a9b7).
